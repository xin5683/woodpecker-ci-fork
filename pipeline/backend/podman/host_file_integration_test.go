//go:build integration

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
	"io/fs"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.podman.io/podman/v6/pkg/bindings"
)

// TestPodmanReadHostFile requires a Podman service on Linux whose machine has
// /etc/crow-host.yaml, at the socket in CROW_TEST_PODMAN_SOCKET, for example
// unix:///run/podman/podman.sock.
func TestPodmanReadHostFile(t *testing.T) {
	socket := os.Getenv("CROW_TEST_PODMAN_SOCKET")
	if socket == "" {
		t.Skip("CROW_TEST_PODMAN_SOCKET is not set")
	}
	conn, err := bindings.NewConnection(t.Context(), socket)
	require.NoError(t, err)
	e := &podman{conn: conn, osType: "linux"}

	got, err := e.ReadHostFile(t.Context(), "/etc/crow-host.yaml")
	require.NoError(t, err)
	assert.NotEmpty(t, got)

	_, err = e.ReadHostFile(t.Context(), "/etc/crow-missing.yaml")
	assert.ErrorIs(t, err, fs.ErrNotExist)
	_, err = e.ReadHostFile(t.Context(), "/nonexistent-dir/host.yaml")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

// TestPodmanHostLedger requires a Podman service as for TestPodmanReadHostFile,
// whose machine has a writable /var/lib/crow-host-ledger directory.
func TestPodmanHostLedger(t *testing.T) {
	socket := os.Getenv("CROW_TEST_PODMAN_SOCKET")
	if socket == "" {
		t.Skip("CROW_TEST_PODMAN_SOCKET is not set")
	}
	conn, err := bindings.NewConnection(t.Context(), socket)
	require.NoError(t, err)
	first := &podman{conn: conn, osType: "linux"}
	second := &podman{conn: conn, osType: "linux"}

	require.NoError(t, first.WriteLedger(t.Context(), "/var/lib/crow-host-ledger", "a.json", []byte(`{"workflows":1}`)))
	require.NoError(t, second.WriteLedger(t.Context(), "/var/lib/crow-host-ledger", "b.json", []byte(`{"workflows":2}`)))
	entries, err := first.ReadLedger(t.Context(), "/var/lib/crow-host-ledger")
	require.NoError(t, err)
	assert.Equal(t, []byte(`{"workflows":1}`), entries["a.json"])
	assert.Equal(t, []byte(`{"workflows":2}`), entries["b.json"])
	assert.Equal(t, first.ledgerProbe.Load().id, second.ledgerProbe.Load().id, "agents share the probe")

	_, err = first.ReadLedger(t.Context(), "/nonexistent-ledger")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}
