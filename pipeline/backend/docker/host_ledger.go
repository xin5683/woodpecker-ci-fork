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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

// The usage ledger directory is mounted here in its probe container.
const ledgerMountPoint = "/ledger"

// ledgerProbe is the probe container of a ledger directory.
type ledgerProbe struct {
	id  string
	dir string
}

// WriteLedger writes an entry of the host's usage ledger, see
// backend.HostLedger. Like ReadHostFile it goes through a container that is
// created but never started, here one kept per ledger directory and shared by
// all agents on the daemon, with the directory mounted writable.
func (e *docker) WriteLedger(ctx context.Context, dir, name string, data []byte) error {
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), ModTime: time.Now(), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	if _, err := tw.Write(data); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return e.withLedgerProbe(ctx, dir, func(id string) error {
		_, err := e.client.CopyToContainer(ctx, id, client.CopyToContainerOptions{
			DestinationPath: ledgerMountPoint,
			Content:         bytes.NewReader(archive.Bytes()),
		})
		return err
	})
}

// ReadLedger reads all entries of the host's usage ledger, see
// backend.HostLedger.
func (e *docker) ReadLedger(ctx context.Context, dir string) (map[string][]byte, error) {
	var entries map[string][]byte
	err := e.withLedgerProbe(ctx, dir, func(id string) error {
		res, err := e.client.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: ledgerMountPoint + "/."})
		if err != nil {
			return err
		}
		defer res.Content.Close()
		entries, err = readTarFiles(res.Content)
		return err
	})
	return entries, err
}

// withLedgerProbe runs fn with the id of the ledger probe container for dir,
// creating it when it does not exist. A probe that vanished in the meantime,
// for example removed by an admin, is recreated once.
func (e *docker) withLedgerProbe(ctx context.Context, dir string, fn func(id string) error) error {
	if e.info.OSType != "linux" {
		return fmt.Errorf("usage ledger through a %s daemon: %w", e.info.OSType, errors.ErrUnsupported)
	}
	for attempt := 0; ; attempt++ {
		id, err := e.ledgerProbeFor(ctx, dir)
		if err != nil {
			return err
		}
		err = fn(id)
		if err == nil || attempt > 0 || !errdefs.IsNotFound(err) {
			return err
		}
		e.ledgerProbe.Store(nil)
	}
}

// ledgerProbeFor returns the probe container for the ledger directory. Its name
// is derived from the directory, so every agent on the daemon uses the same
// one and restarts leave nothing behind.
func (e *docker) ledgerProbeFor(ctx context.Context, dir string) (string, error) {
	if probe := e.ledgerProbe.Load(); probe != nil && probe.dir == dir {
		return probe.id, nil
	}
	if err := e.ensureHostProbeImage(ctx); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(dir))
	name := "crow-host-ledger-" + hex.EncodeToString(sum[:6])

	created, err := e.client.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: name,
		Config: &container.Config{
			Image:           hostProbeImage,
			Cmd:             []string{"/never-started"},
			NetworkDisabled: true,
		},
		HostConfig: &container.HostConfig{
			NetworkMode: "none",
			Mounts: []mount.Mount{{
				Type:   mount.TypeBind,
				Source: path.Clean(dir),
				Target: ledgerMountPoint,
			}},
		},
	})
	id := created.ID
	switch {
	case err == nil:
	case errdefs.IsConflict(err):
		// Another agent on the daemon created it first.
		existing, inspectErr := e.client.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
		if inspectErr != nil {
			return "", fmt.Errorf("inspect usage ledger probe: %w", inspectErr)
		}
		id = existing.Container.ID
	case errdefs.IsInvalidArgument(err) && strings.Contains(err.Error(), "does not exist"):
		return "", fmt.Errorf("usage ledger %s: %w", dir, fs.ErrNotExist)
	default:
		return "", fmt.Errorf("create usage ledger probe: %w", err)
	}
	e.ledgerProbe.Store(&ledgerProbe{id: id, dir: dir})
	return id, nil
}

// readTarFiles returns the regular files of a tar stream by base name,
// skipping hidden ones such as temporary files of agents writing natively.
func readTarFiles(r io.Reader) (map[string][]byte, error) {
	files := make(map[string][]byte)
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read usage ledger archive: %w", err)
		}
		name := path.Base(hdr.Name)
		if hdr.Typeflag != tar.TypeReg || strings.HasPrefix(name, ".") || hdr.Size > maxHostFileSize {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxHostFileSize))
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
}
