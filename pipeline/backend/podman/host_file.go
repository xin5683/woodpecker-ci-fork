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

package podman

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

	spec "github.com/opencontainers/runtime-spec/specs-go"
	"github.com/rs/zerolog/log"
	"go.podman.io/podman/v6/pkg/bindings/containers"
	"go.podman.io/podman/v6/pkg/bindings/images"
	"go.podman.io/podman/v6/pkg/specgen"
)

const (
	// The probe image is empty and imported once. Containers from it are
	// created to bind-mount a host directory and copy a file out of it, but
	// never started, so the image needs no files at all.
	hostProbeImage = "localhost/crow-host-probe:1"
	// The host directory is mounted here in the probe container.
	hostProbeMountPoint = "/host"
	// A host file read through Podman may be at most this large.
	maxHostFileSize = 1 << 20
)

// ReadHostFile reads a file from the machine running Podman, which is the
// machine running the workloads even when the agent runs in a container or
// talks to a remote Podman service. See backend.HostFileReader.
//
// Like the Docker backend, it creates, but never starts, a container from an
// empty image with the file's directory mounted read-only, and copies the
// file out of it through the API.
func (e *podman) ReadHostFile(ctx context.Context, hostPath string) ([]byte, error) {
	if e.osType != "linux" {
		return nil, fmt.Errorf("reading host files through Podman on %s: %w", e.osType, errors.ErrUnsupported)
	}
	if err := e.ensureHostProbeImage(); err != nil {
		return nil, err
	}

	dir, name := path.Split(hostPath)
	s := specgen.NewSpecGenerator(hostProbeImage, false)
	s.Name = "crow-host-probe-" + strings.ToLower(rand.Text())
	s.Command = []string{"/never-started"}
	s.NetNS = specgen.Namespace{NSMode: specgen.NoNetwork}
	s.Mounts = []spec.Mount{{
		Type:        "bind",
		Source:      path.Clean(dir),
		Destination: hostProbeMountPoint,
		Options:     []string{"ro"},
	}}
	//nolint:contextcheck // Podman SDK uses context embedded in connection
	created, err := containers.CreateWithSpec(e.conn, s, nil)
	if err != nil {
		// A missing bind source is rejected when the container is created.
		if strings.Contains(err.Error(), "no such file or directory") {
			return nil, fmt.Errorf("%s: %w", hostPath, fs.ErrNotExist)
		}
		return nil, fmt.Errorf("create host probe container: %w", err)
	}
	defer func() {
		if _, err := containers.Remove(e.conn, created.ID, new(containers.RemoveOptions).WithForce(true)); err != nil {
			log.Warn().Err(err).Str("container", created.ID).Msg("could not remove host probe container")
		}
	}()

	var archive bytes.Buffer
	//nolint:contextcheck // Podman SDK uses context embedded in connection
	copyFile, err := containers.CopyToArchive(e.conn, created.ID, path.Join(hostProbeMountPoint, name), &archive)
	if err == nil {
		err = copyFile()
	}
	if err != nil {
		if isNotFound(err) {
			return nil, fmt.Errorf("%s: %w", hostPath, fs.ErrNotExist)
		}
		return nil, fmt.Errorf("copy %s from host probe container: %w", hostPath, err)
	}
	return readSingleFileFromTar(&archive)
}

// ensureHostProbeImage imports the empty probe image unless Podman has it.
func (e *podman) ensureHostProbeImage() error {
	exists, err := images.Exists(e.conn, hostProbeImage, nil)
	if err != nil {
		return fmt.Errorf("inspect host probe image: %w", err)
	}
	if exists {
		return nil
	}
	var empty bytes.Buffer
	if err := tar.NewWriter(&empty).Close(); err != nil {
		return err
	}
	if _, err := images.Import(e.conn, &empty, new(images.ImportOptions).WithReference(hostProbeImage)); err != nil {
		return fmt.Errorf("import host probe image: %w", err)
	}
	return nil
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
