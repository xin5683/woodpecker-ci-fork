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

package hostcapacity

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
)

const gib = int64(1) << 30

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    *Host
		wantErr string
	}{
		{
			name: "full file",
			in:   "id: build-box-1\nmem: 56GiB\ncpus: 16\ncpu-overcommit: 2\ncgroup-parent: crow.slice\n",
			want: &Host{ID: "build-box-1", Mem: 56 * gib, MilliCPUs: 32000, CgroupParent: "crow.slice"},
		},
		{
			name: "memory only, overcommit defaults to 1",
			in:   "mem: 8Gi\n",
			want: &Host{Mem: 8 * gib},
		},
		{
			name: "fractional cpus",
			in:   "cpus: 7.5\n",
			want: &Host{MilliCPUs: 7500},
		},
		{name: "unknown key", in: "memory: 8Gi\n", wantErr: "parse host file"},
		{name: "no limit", in: "id: x\n", wantErr: "neither mem nor cpus"},
		{name: "bad memory", in: "mem: lots\n", wantErr: "host file mem"},
		{name: "negative cpus", in: "cpus: -1\n", wantErr: "must not be negative"},
		{name: "overcommit below 1", in: "cpus: 4\ncpu-overcommit: 0.5\n", wantErr: "at least 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse([]byte(tt.in))
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// fakeFiles is a ReadFunc over an in-memory file system.
type fakeFiles struct {
	mu    sync.Mutex
	files map[string]string
	err   error
}

func (f *fakeFiles) set(path, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[path] = content
}

func (f *fakeFiles) read(_ context.Context, path string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	content, ok := f.files[path]
	if !ok {
		return nil, fmt.Errorf("%s: %w", path, fs.ErrNotExist)
	}
	return []byte(content), nil
}

func TestLoad(t *testing.T) {
	t.Run("no host file", func(t *testing.T) {
		files := &fakeFiles{files: map[string]string{}}
		host, err := Load(t.Context(), files.read, "linux")
		require.NoError(t, err)
		assert.Nil(t, host)
	})

	t.Run("id falls back to the machine id", func(t *testing.T) {
		files := &fakeFiles{files: map[string]string{
			"/etc/crow-host.yaml": "mem: 8Gi\n",
			"/etc/machine-id":     "0123abcd\n",
		}}
		host, err := Load(t.Context(), files.read, "linux")
		require.NoError(t, err)
		assert.Equal(t, "0123abcd", host.ID)
	})

	t.Run("no id and no machine id", func(t *testing.T) {
		files := &fakeFiles{files: map[string]string{`C:\ProgramData\crow\host.yaml`: "mem: 8Gi\n"}}
		_, err := Load(t.Context(), files.read, "windows")
		assert.ErrorContains(t, err, "set id")
	})

	t.Run("read errors are returned", func(t *testing.T) {
		files := &fakeFiles{err: errors.New("daemon down")}
		_, err := Load(t.Context(), files.read, "linux")
		assert.ErrorContains(t, err, "daemon down")
	})
}

func TestMachineID(t *testing.T) {
	files := &fakeFiles{files: map[string]string{"/etc/machine-id": "0123abcd\n"}}
	assert.Equal(t, "0123abcd", MachineID(t.Context(), files.read, "linux"))
	assert.Empty(t, MachineID(t.Context(), files.read, "darwin"), "only Linux hosts have a machine id")
	assert.Empty(t, MachineID(t.Context(), (&fakeFiles{files: map[string]string{}}).read, "linux"))
}

func TestCapacity(t *testing.T) {
	host := &Host{ID: "box", Mem: 16 * gib, MilliCPUs: 8000}

	got, err := Capacity(nil, "m1", Workflow{})
	require.NoError(t, err)
	assert.Equal(t, rpc.HostCapacity{Machine: "m1"}, got, "no host file reports no group, but still the machine")

	got, err = Capacity(host, "m1", Workflow{Mem: 4 * gib, MilliCPUs: 2000})
	require.NoError(t, err)
	assert.Equal(t, rpc.HostCapacity{
		Group: "box", Machine: "m1", BudgetMem: 16 * gib, BudgetMilliCPUs: 8000, WorkflowMem: 4 * gib, WorkflowMilliCPUs: 2000,
	}, got)

	_, err = Capacity(host, "m1", Workflow{MilliCPUs: 2000})
	assert.ErrorContains(t, err, "CROW_WORKFLOW_MEM")
	_, err = Capacity(host, "m1", Workflow{Mem: 4 * gib})
	assert.ErrorContains(t, err, "CROW_WORKFLOW_CPUS")
	_, err = Capacity(&Host{ID: "box", Mem: 16 * gib}, "m1", Workflow{Mem: 4 * gib})
	assert.NoError(t, err, "an unlimited resource needs no reservation")
}

func TestWatcher(t *testing.T) {
	files := &fakeFiles{files: map[string]string{"/etc/crow-host.yaml": "id: box\nmem: 8Gi\n"}}
	reload := make(chan struct{})
	changes := make(chan *Host, 4)
	w := &Watcher{
		Read:     files.read,
		GOOS:     "linux",
		Interval: time.Hour, // only reloads drive this test
		Reload:   reload,
		OnChange: func(h *Host) { changes <- h },
	}
	start, err := Load(t.Context(), files.read, "linux")
	require.NoError(t, err)
	go w.Run(t.Context(), start)

	reload <- struct{}{}
	files.set("/etc/crow-host.yaml", "id: box\nmem: 4Gi\n")
	reload <- struct{}{}
	select {
	case h := <-changes:
		assert.Equal(t, 4*gib, h.Mem, "an unchanged file is not reported, the edit is")
	case <-time.After(5 * time.Second):
		t.Fatal("expected the edit to be reported")
	}

	files.set("/etc/crow-host.yaml", "mem: [broken\n")
	reload <- struct{}{}
	files.set("/etc/crow-host.yaml", "id: box\nmem: 4Gi\n")
	reload <- struct{}{}
	select {
	case h := <-changes:
		t.Fatalf("a broken file keeps the previous budget, got %+v", h)
	case <-time.After(100 * time.Millisecond):
	}

	files.mu.Lock()
	delete(files.files, "/etc/crow-host.yaml")
	files.mu.Unlock()
	reload <- struct{}{}
	select {
	case h := <-changes:
		assert.Nil(t, h, "a removed file drops the agent out of its group")
	case <-time.After(5 * time.Second):
		t.Fatal("expected the removal to be reported")
	}
}
