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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	spec "github.com/opencontainers/runtime-spec/specs-go"
	"go.podman.io/podman/v6/pkg/bindings/containers"
	"go.podman.io/podman/v6/pkg/errorhandling"
	"go.podman.io/podman/v6/pkg/specgen"
)

// The usage ledger directory is mounted here in its probe container.
const ledgerMountPoint = "/ledger"

// ledgerProbe is the probe container of a ledger directory.
type ledgerProbe struct {
	id  string
	dir string
}

// WriteLedger writes an entry of the host's usage ledger, see
// backend.HostLedger, through a never-started container kept per ledger
// directory and shared by all agents on the Podman service.
func (e *podman) WriteLedger(_ context.Context, dir, name string, data []byte) error {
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
	return e.withLedgerProbe(dir, func(id string) error {
		copyIn, err := containers.CopyFromArchive(e.conn, id, ledgerMountPoint, bytes.NewReader(archive.Bytes()))
		if err != nil {
			return err
		}
		return copyIn()
	})
}

// ReadLedger reads all entries of the host's usage ledger, see
// backend.HostLedger.
func (e *podman) ReadLedger(_ context.Context, dir string) (map[string][]byte, error) {
	var entries map[string][]byte
	err := e.withLedgerProbe(dir, func(id string) error {
		var archive bytes.Buffer
		copyOut, err := containers.CopyToArchive(e.conn, id, ledgerMountPoint+"/.", &archive)
		if err == nil {
			err = copyOut()
		}
		if err != nil {
			return err
		}
		entries, err = readTarFiles(&archive)
		return err
	})
	return entries, err
}

// withLedgerProbe runs fn with the id of the ledger probe container for dir,
// recreating a probe that vanished once.
func (e *podman) withLedgerProbe(dir string, fn func(id string) error) error {
	if e.osType != "linux" {
		return fmt.Errorf("usage ledger through Podman on %s: %w", e.osType, errors.ErrUnsupported)
	}
	for attempt := 0; ; attempt++ {
		id, err := e.ledgerProbeFor(dir)
		if err != nil {
			return err
		}
		err = fn(id)
		if err == nil || attempt > 0 || !isNotFound(err) {
			return err
		}
		e.ledgerProbe.Store(nil)
	}
}

// ledgerProbeFor returns the probe container for the ledger directory, named
// after the directory so every agent on the service shares it.
func (e *podman) ledgerProbeFor(dir string) (string, error) {
	if probe := e.ledgerProbe.Load(); probe != nil && probe.dir == dir {
		return probe.id, nil
	}
	if err := e.ensureHostProbeImage(); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(dir))
	name := "crow-host-ledger-" + hex.EncodeToString(sum[:6])

	if exists, err := containers.Exists(e.conn, name, nil); err != nil {
		return "", fmt.Errorf("inspect usage ledger probe: %w", err)
	} else if exists {
		existing, err := containers.Inspect(e.conn, name, nil)
		if err != nil {
			return "", fmt.Errorf("inspect usage ledger probe: %w", err)
		}
		e.ledgerProbe.Store(&ledgerProbe{id: existing.ID, dir: dir})
		return existing.ID, nil
	}

	s := specgen.NewSpecGenerator(hostProbeImage, false)
	s.Name = name
	s.Command = []string{"/never-started"}
	s.NetNS = specgen.Namespace{NSMode: specgen.NoNetwork}
	s.Mounts = []spec.Mount{{Type: "bind", Source: path.Clean(dir), Destination: ledgerMountPoint}}
	created, err := containers.CreateWithSpec(e.conn, s, nil)
	if err != nil {
		if strings.Contains(err.Error(), "no such file or directory") {
			return "", fmt.Errorf("usage ledger %s: %w", dir, fs.ErrNotExist)
		}
		return "", fmt.Errorf("create usage ledger probe: %w", err)
	}
	e.ledgerProbe.Store(&ledgerProbe{id: created.ID, dir: dir})
	return created.ID, nil
}

// isNotFound reports whether a Podman API error is a 404. Copying into a
// container reports only the HTTP status as text.
func isNotFound(err error) bool {
	var model *errorhandling.ErrorModel
	if errors.As(err, &model) {
		return model.Code() == http.StatusNotFound
	}
	return strings.HasPrefix(err.Error(), "404 ")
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
