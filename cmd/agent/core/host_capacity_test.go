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

package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/agent/hostcapacity"
	backend_mocks "codefloe.com/crowci/crow/v7/pipeline/backend/types/mocks"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	rpc_mocks "codefloe.com/crowci/crow/v7/pipeline/rpc/mocks"
)

const gib = int64(1) << 30

// reservationFor parses args with the agent's flags and the VM size flags of
// the Tart backend, and returns the workflow reservation for the backend.
func reservationFor(t *testing.T, backendName string, limitMem, limitCPUQuota int64, args ...string) (hostcapacity.Workflow, error) {
	t.Helper()
	var got hostcapacity.Workflow
	var gotErr error
	cmd := &cli.Command{
		Flags: append(append([]cli.Flag{}, flags...),
			&cli.StringFlag{Name: "backend-tart-memory"},
			&cli.IntFlag{Name: "backend-tart-cpu"},
		),
		Action: func(_ context.Context, c *cli.Command) error {
			got, gotErr = workflowReservation(c, backendName, limitMem, limitCPUQuota)
			return nil
		},
	}
	require.NoError(t, cmd.Run(t.Context(), append([]string{"agent"}, args...)))
	return got, gotErr
}

func TestWorkflowReservation(t *testing.T) {
	t.Run("docker defaults to the per-container limits", func(t *testing.T) {
		w, err := reservationFor(t, "docker", 4*gib, 200000)
		require.NoError(t, err)
		assert.Equal(t, hostcapacity.Workflow{Mem: 4 * gib, MilliCPUs: 2000}, w)
	})

	t.Run("flags override the backend limits", func(t *testing.T) {
		w, err := reservationFor(t, "docker", 4*gib, 200000, "--workflow-mem", "12Gi", "--workflow-cpus", "1500m")
		require.NoError(t, err)
		assert.Equal(t, hostcapacity.Workflow{Mem: 12 * gib, MilliCPUs: 1500}, w)
	})

	t.Run("tart defaults to the VM size", func(t *testing.T) {
		w, err := reservationFor(t, "tart", 0, 0, "--backend-tart-memory", "8Gi", "--backend-tart-cpu", "4")
		require.NoError(t, err)
		assert.Equal(t, hostcapacity.Workflow{Mem: 8 * gib, MilliCPUs: 4000}, w)
	})

	t.Run("local has no default", func(t *testing.T) {
		w, err := reservationFor(t, "local", 0, 0)
		require.NoError(t, err)
		assert.Equal(t, hostcapacity.Workflow{}, w)
	})

	t.Run("invalid values are rejected", func(t *testing.T) {
		_, err := reservationFor(t, "local", 0, 0, "--workflow-mem", "lots")
		assert.ErrorContains(t, err, "workflow-mem")
	})
}

func TestHostCapacityStateApply(t *testing.T) {
	engine := &struct {
		*backend_mocks.MockBackend
		*backend_mocks.MockCgroupParentSetter
	}{backend_mocks.NewMockBackend(t), backend_mocks.NewMockCgroupParentSetter(t)}
	client := rpc_mocks.NewMockPeer(t)
	s := &hostCapacityState{
		workflow:    hostcapacity.Workflow{Mem: 4 * gib, MilliCPUs: 2000},
		machine:     "m1",
		machineName: "artemis",
		engine:      engine,
		client:      client,
	}

	host := &hostcapacity.Host{ID: "box", Mem: 16 * gib, MilliCPUs: 8000, CgroupParent: "crow.slice"}
	want := rpc.HostCapacity{Group: "box", Machine: "m1", MachineName: "artemis", BudgetMem: 16 * gib, BudgetMilliCPUs: 8000, WorkflowMem: 4 * gib, WorkflowMilliCPUs: 2000}
	engine.MockCgroupParentSetter.EXPECT().SetCgroupParent("crow.slice").Once()
	client.EXPECT().SetHostCapacity(want).Once()
	require.NoError(t, s.apply(host))
	assert.Equal(t, &want, s.get())

	// A removed host file leaves the group and the parent cgroup.
	engine.MockCgroupParentSetter.EXPECT().SetCgroupParent("").Once()
	client.EXPECT().SetHostCapacity(rpc.HostCapacity{Machine: "m1", MachineName: "artemis"}).Once()
	require.NoError(t, s.apply(nil))
	assert.Equal(t, &rpc.HostCapacity{Machine: "m1", MachineName: "artemis"}, s.get())

	// A host the agent cannot account for changes nothing.
	s.workflow = hostcapacity.Workflow{MilliCPUs: 2000}
	assert.ErrorContains(t, s.apply(host), "CROW_WORKFLOW_MEM")
	assert.Equal(t, &rpc.HostCapacity{Machine: "m1", MachineName: "artemis"}, s.get())
	client.AssertNotCalled(t, "SetHostCapacity", mock.MatchedBy(func(c rpc.HostCapacity) bool { return c.Group == "box" && c.WorkflowMem == 0 }))
}

// memLedger is an in-memory usage ledger.
type memLedger struct {
	dirs    map[string]map[string][]byte
	writes  int
	missing bool
}

func (m *memLedger) WriteLedger(_ context.Context, dir, name string, data []byte) error {
	if m.missing {
		return fs.ErrNotExist
	}
	if m.dirs[dir] == nil {
		m.dirs[dir] = map[string][]byte{}
	}
	m.dirs[dir][name] = data
	m.writes++
	return nil
}

func (m *memLedger) ReadLedger(_ context.Context, dir string) (map[string][]byte, error) {
	if m.missing {
		return nil, fs.ErrNotExist
	}
	return maps.Clone(m.dirs[dir]), nil
}

func (m *memLedger) entry(t *testing.T, instance string) hostcapacity.LedgerEntry {
	t.Helper()
	var e hostcapacity.LedgerEntry
	require.NoError(t, json.Unmarshal(m.dirs["/ledger"][hostcapacity.EntryName(instance)], &e))
	return e
}

func TestHostLedger(t *testing.T) {
	client := rpc_mocks.NewMockPeer(t)
	client.EXPECT().SetHostCapacity(mock.Anything).Maybe()
	engine := backend_mocks.NewMockBackend(t)
	engine.EXPECT().Name().Return("local").Maybe()
	state := &hostCapacityState{workflow: hostcapacity.Workflow{Mem: 4 * gib, MilliCPUs: 1000}, machine: "m1", engine: engine, client: client}
	require.NoError(t, state.apply(&hostcapacity.Host{ID: "box", Mem: 16 * gib, Ledger: "/ledger"}))
	state.setInstance("self")

	now := time.Unix(10_000, 0)
	store := &memLedger{dirs: map[string]map[string][]byte{"/ledger": {
		"other.json": []byte(fmt.Sprintf(`{"group":"box","machine":"m1","workflows":1,"mem":%d,"updated":%d}`, 8*gib, now.Unix())),
	}}}
	l := &hostLedger{state: state, store: store, now: func() time.Time { return now }, acquired: 2}

	l.tick(t.Context())
	assert.Equal(t, hostcapacity.LedgerEntry{Group: "box", Machine: "m1", Workflows: 2, Mem: 8 * gib, MilliCPUs: 2000, Updated: now.Unix()}, store.entry(t, "self"))
	assert.Equal(t, []rpc.HostUsage{{Instance: "other", Workflows: 1, Mem: 8 * gib}}, state.get().Usage, "the other server's workflow is reported")
	assert.Equal(t, "self", state.get().Instance)

	now = now.Add(10 * time.Second)
	l.tick(t.Context())
	assert.Equal(t, 1, store.writes, "an unchanged entry is not rewritten right away")
	l.acquired = 1
	l.tick(t.Context())
	assert.Equal(t, 2, store.writes, "a change is written at once")
	now = now.Add(hostLedgerRewrite)
	l.tick(t.Context())
	assert.Equal(t, 3, store.writes, "and an unchanged one every minute")

	// A new agent id clears the entry under the old one.
	state.setInstance("self-2")
	l.tick(t.Context())
	assert.Zero(t, store.entry(t, "self").Workflows)
	assert.Equal(t, int64(1), store.entry(t, "self-2").Workflows)

	// Shutting down clears the entry.
	l.clear(t.Context())
	assert.Zero(t, store.entry(t, "self-2").Workflows)
	assert.Empty(t, state.get().Usage)
}

func TestHostLedgerMissingDirectory(t *testing.T) {
	client := rpc_mocks.NewMockPeer(t)
	client.EXPECT().SetHostCapacity(mock.Anything).Maybe()
	engine := backend_mocks.NewMockBackend(t)
	engine.EXPECT().Name().Return("local").Maybe()
	state := &hostCapacityState{workflow: hostcapacity.Workflow{Mem: 4 * gib}, machine: "m1", engine: engine, client: client}
	require.NoError(t, state.apply(&hostcapacity.Host{ID: "box", Mem: 16 * gib, Ledger: "/ledger"}))
	state.setInstance("self")

	l := &hostLedger{state: state, store: &memLedger{missing: true}, now: time.Now, acquired: 1}
	l.tick(t.Context())
	assert.True(t, l.warnedNotExist)
	assert.Empty(t, state.get().Usage)
}

func TestHostLedgerGate(t *testing.T) {
	client := rpc_mocks.NewMockPeer(t)
	client.EXPECT().SetHostCapacity(mock.Anything).Maybe()
	engine := backend_mocks.NewMockBackend(t)
	engine.EXPECT().Name().Return("local").Maybe()
	state := &hostCapacityState{workflow: hostcapacity.Workflow{Mem: 1 * gib}, machine: "m1", engine: engine, client: client}
	require.NoError(t, state.apply(&hostcapacity.Host{ID: "box", Mem: 2 * gib, Ledger: "/ledger"}))
	state.setInstance("self")

	other := func(workflows int64) []byte {
		return []byte(fmt.Sprintf(`{"group":"box","machine":"m1","workflows":%d,"mem":%d,"updated":%d}`, workflows, workflows*gib, time.Now().Unix()))
	}
	store := &memLedger{dirs: map[string]map[string][]byte{"/ledger": {"other.json": other(1)}}}
	var mu sync.Mutex
	l := &hostLedger{
		state: state,
		store: lockedLedger{store: store, mu: &mu},
		now:   time.Now,
		retry: func() time.Duration { return time.Millisecond },
	}

	// 1 GiB of another server's agent plus this one fills the 2 GiB host.
	releaseFirst, err := l.Acquire(t.Context())
	require.NoError(t, err)

	acquired := make(chan func(), 1)
	go func() {
		release, err := l.Acquire(t.Context())
		if err == nil {
			acquired <- release
		}
	}()
	select {
	case <-acquired:
		t.Fatal("a second workflow must wait while the host is full")
	case <-time.After(50 * time.Millisecond):
	}
	// The other server's workflow finishes.
	mu.Lock()
	store.dirs["/ledger"]["other.json"] = other(0)
	mu.Unlock()
	var releaseSecond func()
	select {
	case releaseSecond = <-acquired:
	case <-time.After(5 * time.Second):
		t.Fatal("the held workflow must start once there is room")
	}

	releaseFirst()
	releaseFirst()
	mu.Lock()
	assert.Equal(t, int64(1), store.entry(t, "self").Workflows, "releasing twice gives the room back once")
	mu.Unlock()
	releaseSecond()

	// A canceled wait returns.
	mu.Lock()
	store.dirs["/ledger"]["other.json"] = other(2)
	mu.Unlock()
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(errors.New("canceled by user"))
	_, err = l.Acquire(ctx)
	assert.EqualError(t, err, "canceled by user")
}

func TestHostLedgerGateWithoutHostFile(t *testing.T) {
	client := rpc_mocks.NewMockPeer(t)
	client.EXPECT().SetHostCapacity(mock.Anything).Maybe()
	state := &hostCapacityState{client: client}
	l := &hostLedger{state: state, store: &memLedger{}, now: time.Now}
	release, err := l.Acquire(t.Context())
	require.NoError(t, err, "without a host file nothing is held")
	release()
	l.Claim()()
}

// lockedLedger guards a memLedger the test also changes concurrently.
type lockedLedger struct {
	store *memLedger
	mu    *sync.Mutex
}

func (l lockedLedger) WriteLedger(ctx context.Context, dir, name string, data []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.store.WriteLedger(ctx, dir, name, data)
}

func (l lockedLedger) ReadLedger(ctx context.Context, dir string) (map[string][]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.store.ReadLedger(ctx, dir)
}
