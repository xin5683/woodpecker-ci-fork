// Copyright 2026 Crow CI Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package hostcapacity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
)

func entryJSON(t *testing.T, e LedgerEntry) []byte {
	t.Helper()
	data, err := json.Marshal(e)
	require.NoError(t, err)
	return data
}

func TestInstance(t *testing.T) {
	assert.Equal(t, Instance("grpc.a:443", 3), Instance("grpc.a:443", 3), "stable across restarts")
	assert.NotEqual(t, Instance("grpc.a:443", 3), Instance("grpc.b:443", 3), "unique across servers")
	assert.Len(t, Instance("grpc.a:443", 3), 16)
}

func TestOthers(t *testing.T) {
	now := time.Unix(10_000, 0)
	live := now.Add(-time.Minute).Unix()
	entries := map[string][]byte{
		"self.json":      entryJSON(t, LedgerEntry{Group: "box", Machine: "m1", Workflows: 2, Updated: live}),
		"other.json":     entryJSON(t, LedgerEntry{Group: "box", Machine: "m1", Workflows: 2, Mem: 8, MilliCPUs: 2000, Updated: live}),
		"idle.json":      entryJSON(t, LedgerEntry{Group: "box", Machine: "m1", Updated: live}),
		"stale.json":     entryJSON(t, LedgerEntry{Group: "box", Machine: "m1", Workflows: 1, Updated: now.Add(-ledgerStaleAfter - time.Second).Unix()}),
		"elsewhere.json": entryJSON(t, LedgerEntry{Group: "box", Machine: "m2", Workflows: 1, Updated: live}),
		"group.json":     entryJSON(t, LedgerEntry{Group: "other", Machine: "m1", Workflows: 1, Updated: live}),
		"broken.json":    []byte("{"),
		"notes.txt":      []byte("x"),
	}
	assert.Equal(t, []rpc.HostUsage{{Instance: "other", Workflows: 2, Mem: 8, MilliCPUs: 2000}}, Others(entries, "self", "box", "m1", now))
}

func TestLocalLedger(t *testing.T) {
	dir := t.TempDir()
	var l LocalLedger
	require.NoError(t, l.WriteLedger(t.Context(), dir, "a.json", []byte("1")))
	require.NoError(t, l.WriteLedger(t.Context(), dir, "a.json", []byte("2")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".b.json.tmp"), []byte("partial"), 0o644))
	entries, err := l.ReadLedger(t.Context(), dir)
	require.NoError(t, err)
	assert.Equal(t, map[string][]byte{"a.json": []byte("2")}, entries)
	info, err := os.Stat(filepath.Join(dir, "a.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), info.Mode().Perm(), "other agents must be able to read it")

	_, err = l.ReadLedger(t.Context(), filepath.Join(dir, "missing"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}
