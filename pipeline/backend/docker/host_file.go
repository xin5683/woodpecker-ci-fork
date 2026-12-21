// Copyright 2026 Crow CI Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
	"github.com/rs/zerolog/log"
)

const (
	// The probe image is empty and imported once. Containers from it are
	// created to bind-mount a host directory and copy a file out of it, but
	// never started, so the image needs no files at all.
	hostProbeImage = "crow-host-probe:1"
	// The host directory is mounted here in the probe container.
	hostProbeMountPoint = "/host"
	// A host file read through the daemon may be at most this large.
	maxHostFileSize = 1 << 20
)

// ReadHostFile reads a file from the machine running the Docker daemon, which
// is the machine running the workloads even when the agent runs in a container
// or talks to a remote daemon. See backend.HostFileReader.
//
// The daemon cannot read host files directly, so this creates, but never
// starts, a container from an empty image with the file's directory mounted
// read-only, and copies the file out of it through the API.
func (e *docker) ReadHostFile(ctx context.Context, hostPath string) ([]byte, error) {
	if e.info.OSType != "linux" {
		return nil, fmt.Errorf("reading host files through a %s daemon: %w", e.info.OSType, errors.ErrUnsupported)
	}
	if err := e.ensureHostProbeImage(ctx); err != nil {
		return nil, err
	}

	dir, name := path.Split(hostPath)
	created, err := e.client.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: "crow-host-probe-" + strings.ToLower(rand.Text()),
		Config: &container.Config{
			Image:           hostProbeImage,
			Cmd:             []string{"/never-started"},
			NetworkDisabled: true,
		},
		HostConfig: &container.HostConfig{
			NetworkMode: "none",
			Mounts: []mount.Mount{{
				Type:     mount.TypeBind,
				Source:   path.Clean(dir),
				Target:   hostProbeMountPoint,
				ReadOnly: true,
			}},
		},
	})
	if err != nil {
		// A missing bind source is rejected when the container is created.
		if errdefs.IsInvalidArgument(err) && strings.Contains(err.Error(), "does not exist") {
			return nil, fmt.Errorf("%s: %w", hostPath, fs.ErrNotExist)
		}
		return nil, fmt.Errorf("create host probe container: %w", err)
	}
	defer func() {
		// Remove with a fresh context so a canceled read does not leave the
		// probe behind.
		if _, err := e.client.ContainerRemove(context.WithoutCancel(ctx), created.ID, client.ContainerRemoveOptions{Force: true}); err != nil {
			log.Warn().Err(err).Str("container", created.ID).Msg("could not remove host probe container")
		}
	}()

	res, err := e.client.CopyFromContainer(ctx, created.ID, client.CopyFromContainerOptions{
		SourcePath: path.Join(hostProbeMountPoint, name),
	})
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, fmt.Errorf("%s: %w", hostPath, fs.ErrNotExist)
		}
		return nil, fmt.Errorf("copy %s from host probe container: %w", hostPath, err)
	}
	defer res.Content.Close()

	return readSingleFileFromTar(res.Content)
}

// ensureHostProbeImage imports the empty probe image unless the daemon has it.
func (e *docker) ensureHostProbeImage(ctx context.Context) error {
	if _, err := e.client.ImageInspect(ctx, hostProbeImage); err == nil {
		return nil
	} else if !errdefs.IsNotFound(err) {
		return fmt.Errorf("inspect host probe image: %w", err)
	}

	var empty bytes.Buffer
	if err := tar.NewWriter(&empty).Close(); err != nil {
		return err
	}
	res, err := e.client.ImageImport(ctx, client.ImageImportSource{Source: &empty, SourceName: "-"}, hostProbeImage, client.ImageImportOptions{
		Message: "empty image Crow uses to read the host file through the daemon",
	})
	if err != nil {
		return fmt.Errorf("import host probe image: %w", err)
	}
	defer res.Close()
	_, err = io.Copy(io.Discard, res)
	return err
}

// readSingleFileFromTar returns the content of the first regular file in a tar
// stream, as returned by the archive endpoint for a single file.
func readSingleFileFromTar(r io.Reader) ([]byte, error) {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("host file is not a regular file: %w", fs.ErrNotExist)
		}
		if err != nil {
			return nil, fmt.Errorf("read host file archive: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if hdr.Size > maxHostFileSize {
			return nil, fmt.Errorf("host file is %d bytes, larger than the %d bytes allowed", hdr.Size, maxHostFileSize)
		}
		return io.ReadAll(io.LimitReader(tr, maxHostFileSize))
	}
}
