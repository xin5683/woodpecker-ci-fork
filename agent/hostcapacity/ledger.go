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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
)

const (
	// An entry older than this no longer counts, for example because its
	// agent died without clearing it. Agents rewrite their entry well within
	// this time.
	ledgerStaleAfter = 3 * time.Minute
	ledgerSuffix     = ".json"
	// An entry is a few hundred bytes; anything much larger is not one.
	maxEntrySize = 64 << 10
	// No entry may claim more than this many workflows.
	maxEntryWorkflows = 1 << 16
)

// LedgerStore reads and writes the usage ledger, a directory on the machine
// running the workloads where every agent with a host file records what it
// runs. It is what lets agents of different Crow servers on one host account
// for each other: each server only knows its own agents' workflows.
type LedgerStore interface {
	// WriteLedger writes the named entry. The directory must exist.
	WriteLedger(ctx context.Context, dir, name string, data []byte) error
	// ReadLedger returns all entries by name. It returns an error wrapping
	// fs.ErrNotExist when the directory does not exist.
	ReadLedger(ctx context.Context, dir string) (map[string][]byte, error)
}

// LedgerEntry is one agent's record in the usage ledger.
type LedgerEntry struct {
	Group     string `json:"group"`
	Machine   string `json:"machine"`
	Workflows int64  `json:"workflows"`
	Mem       int64  `json:"mem"`
	MilliCPUs int64  `json:"milli_cpus"`
	Updated   int64  `json:"updated"`
}

// Instance returns the agent's name in the ledger. It is derived from the
// server address and the agent's id there, so it is stable across restarts of
// an agent that keeps its id, and unique across servers even when two of them
// gave out the same agent id.
func Instance(server string, agentID int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", server, agentID)))
	return hex.EncodeToString(sum[:8])
}

// EntryName is the file name of an instance's ledger entry.
func EntryName(instance string) string {
	return instance + ledgerSuffix
}

// Others returns what the other agents in the group run according to the
// ledger, leaving out the agent's own entry, entries of other groups or
// machines, stale entries and agents running nothing.
func Others(entries map[string][]byte, self, group, machine string, now time.Time) []rpc.HostUsage {
	var usage []rpc.HostUsage
	for name, data := range entries {
		instance, ok := strings.CutSuffix(name, ledgerSuffix)
		if !ok || instance == self {
			continue
		}
		var e LedgerEntry
		if err := json.Unmarshal(data, &e); err != nil {
			continue
		}
		if e.Group != group || e.Machine != machine || e.Workflows <= 0 || e.Mem < 0 || e.MilliCPUs < 0 {
			continue
		}
		e.Workflows = min(e.Workflows, maxEntryWorkflows)
		if now.Sub(time.Unix(e.Updated, 0)) > ledgerStaleAfter {
			continue
		}
		usage = append(usage, rpc.HostUsage{Instance: instance, Workflows: e.Workflows, Mem: e.Mem, MilliCPUs: e.MilliCPUs})
	}
	return usage
}

// LocalLedger is the ledger in a directory the agent can access directly.
type LocalLedger struct{}

// WriteLedger writes the entry atomically, so readers never see half of it.
func (LocalLedger) WriteLedger(_ context.Context, dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// ReadLedger reads every entry in the directory.
func (LocalLedger) ReadLedger(_ context.Context, dir string) (map[string][]byte, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	entries := make(map[string][]byte, len(files))
	for _, f := range files {
		// Every agent on the host can write to the directory, so skip
		// anything but plain files: a symlink to a pipe or to /dev/zero
		// would otherwise block or exhaust the agent.
		if !f.Type().IsRegular() || !strings.HasSuffix(f.Name(), ledgerSuffix) || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		data, err := readEntry(filepath.Join(dir, f.Name()))
		if err != nil {
			continue
		}
		entries[f.Name()] = data
	}
	return entries, nil
}

// readEntry reads a ledger entry without following a symlink swapped in after
// the directory was listed, and at most maxEntrySize bytes of it.
func readEntry(path string) ([]byte, error) {
	f, err := openNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return io.ReadAll(io.LimitReader(f, maxEntrySize))
}
