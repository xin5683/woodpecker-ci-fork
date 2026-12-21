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

package queue

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server/model"
	mocks_store "codefloe.com/crowci/crow/v7/server/store/mocks"
)

const gib = int64(1) << 30

// groupedAgent returns an agent in host group "box" of owner 1 with a budget of
// 16 GiB and 8 CPUs, reserving mem GiB and cpus CPUs per workflow.
func groupedAgent(id, mem, cpus int64) *model.Agent {
	return &model.Agent{
		ID:                  id,
		OwnerID:             1,
		HostGroup:           "box",
		HostMachine:         "m1",
		HostBudgetMem:       16 * gib,
		HostBudgetMilliCPUs: 8000,
		WorkflowMem:         mem * gib,
		WorkflowMilliCPUs:   cpus * 1000,
	}
}

func TestHostCapacityWithoutGroupsIsNil(t *testing.T) {
	h := newHostCapacity([]*model.Agent{{ID: 1}, {ID: 2}}, map[int64]int{1: 3})
	assert.Nil(t, h, "agents without a host group must leave scheduling unchanged")
	assert.True(t, h.fits(1))
	assert.False(t, h.over(1))
}

func TestHostCapacityFits(t *testing.T) {
	agents := []*model.Agent{groupedAgent(1, 8, 2), groupedAgent(2, 4, 2), {ID: 3}}

	t.Run("budget shared across the agents of a host", func(t *testing.T) {
		// 8 + 4 GiB reserved, 4 GiB left.
		h := newHostCapacity(agents, map[int64]int{1: 1, 2: 1})
		assert.False(t, h.fits(1), "another 8 GiB workflow exceeds the 16 GiB budget")
		assert.True(t, h.fits(2), "another 4 GiB workflow still fits")
		h.reserve(2)
		assert.False(t, h.fits(2), "the budget is used up")
	})

	t.Run("cpu budget limits too", func(t *testing.T) {
		// 4 workflows of 2 CPUs reserve the 8 CPUs, memory has room.
		h := newHostCapacity([]*model.Agent{groupedAgent(1, 1, 2)}, map[int64]int{1: 4})
		assert.False(t, h.fits(1))
	})

	t.Run("agents outside a group always fit", func(t *testing.T) {
		h := newHostCapacity(agents, map[int64]int{1: 2, 3: 10})
		assert.True(t, h.fits(3))
	})

	t.Run("an idle host takes a workflow larger than its budget", func(t *testing.T) {
		h := newHostCapacity([]*model.Agent{groupedAgent(1, 32, 2)}, nil)
		assert.True(t, h.fits(1))
		h.reserve(1)
		assert.False(t, h.fits(1))
	})

	t.Run("groups span owners", func(t *testing.T) {
		other := groupedAgent(4, 4, 2)
		other.OwnerID = 2
		h := newHostCapacity(append(agents, other), map[int64]int{1: 1, 2: 1})
		assert.True(t, h.fits(4))
		h.reserve(4)
		assert.False(t, h.fits(4), "an agent of another owner on the machine shares the budget")
	})

	t.Run("the same host id on another machine is a separate group", func(t *testing.T) {
		copied := groupedAgent(4, 8, 2)
		copied.HostMachine = "m2"
		h := newHostCapacity(append(agents, copied), map[int64]int{1: 2})
		assert.False(t, h.fits(1))
		assert.True(t, h.fits(4))
	})

	t.Run("an agent that does not see its machine's host file gets no work", func(t *testing.T) {
		blind := &model.Agent{ID: 5, OwnerID: 2, HostMachine: "m1"}
		elsewhere := &model.Agent{ID: 6, HostMachine: "m9"}
		h := newHostCapacity(append(agents, blind, elsewhere), nil)
		assert.False(t, h.fits(5))
		assert.Empty(t, h.group(5), "it holds no host when its tasks wait")
		assert.True(t, h.fits(6), "machines without a host group are unaffected")
	})

	t.Run("what a blind agent already runs counts against the group", func(t *testing.T) {
		// It started two workflows before the agents that see the file joined.
		// Each counts as the group's largest reservation, 8 GiB, filling 16 GiB.
		blind := &model.Agent{ID: 5, HostMachine: "m1"}
		h := newHostCapacity(append(agents, blind), map[int64]int{5: 2})
		assert.False(t, h.fits(2), "a 4 GiB workflow no longer fits")
		assert.False(t, h.over(5))
	})

	t.Run("a blind agent is held back even when no group has room to track", func(t *testing.T) {
		// Only the grouped agent's machine matters; it need not be polling.
		h := newHostCapacity([]*model.Agent{groupedAgent(1, 8, 2), {ID: 5, HostMachine: "m1"}}, nil)
		require.NotNil(t, h)
		assert.False(t, h.fits(5))
	})

	t.Run("the smallest reported budget wins", func(t *testing.T) {
		stale := groupedAgent(2, 4, 1)
		stale.HostBudgetMem = 8 * gib
		h := newHostCapacity([]*model.Agent{groupedAgent(1, 4, 1), stale}, map[int64]int{1: 1})
		assert.True(t, h.fits(2))
		h.reserve(2)
		assert.False(t, h.fits(1), "8 GiB budget is used up even though agent 1 reports 16 GiB")
	})

	t.Run("a zero budget is unlimited", func(t *testing.T) {
		a := groupedAgent(1, 8, 2)
		a.HostBudgetMem = 0
		h := newHostCapacity([]*model.Agent{a}, map[int64]int{1: 3})
		assert.True(t, h.fits(1), "only the CPU budget applies: 6 of 8 CPUs")
	})

	t.Run("a held group takes nothing", func(t *testing.T) {
		h := newHostCapacity(agents, nil)
		h.hold([]string{h.group(2)})
		assert.False(t, h.fits(1))
		assert.False(t, h.fits(2))
		assert.True(t, h.fits(3))
	})
}

// scopedAgent is groupedAgent reserving 8 GiB, scoped to organization org and
// owned by owner.
func scopedAgent(id, owner, org int64) *model.Agent {
	a := groupedAgent(id, 8, 1)
	a.OwnerID = owner
	a.OrgIDs = model.JSONSliceInt64{org}
	return a
}

func TestHostCapacityTrust(t *testing.T) {
	t.Run("a scoped agent joins the admin's group but cannot lower its budget", func(t *testing.T) {
		tiny := scopedAgent(2, 7, 70)
		tiny.HostBudgetMem = 1 * gib
		h := newHostCapacity([]*model.Agent{groupedAgent(1, 8, 1), tiny}, map[int64]int{2: 1})
		assert.Equal(t, h.group(1), h.group(2), "it shares the admin's budget")
		assert.True(t, h.fits(1), "8 of 16 GiB used: its 1 GiB budget is ignored")
		h.reserve(1)
		assert.False(t, h.fits(2), "and its workflows count against the budget")
	})

	t.Run("a scoped agent's group does not hold back another owner's agents", func(t *testing.T) {
		claim := scopedAgent(2, 7, 70)
		victim := &model.Agent{ID: 3, OwnerID: 8, OrgIDs: model.JSONSliceInt64{80}, HostMachine: "m1"}
		admin := &model.Agent{ID: 4, HostMachine: "m1"}
		h := newHostCapacity([]*model.Agent{claim, victim, admin}, nil)
		assert.True(t, h.fits(3), "an organization cannot stop another owner's agent")
		assert.True(t, h.fits(4), "nor a global agent")
		assert.NotEqual(t, h.group(2), h.group(1))
	})

	t.Run("a scoped agent's group holds back agents of its own owner", func(t *testing.T) {
		own := scopedAgent(2, 7, 70)
		blind := &model.Agent{ID: 3, OwnerID: 7, OrgIDs: model.JSONSliceInt64{70}, HostMachine: "m1"}
		h := newHostCapacity([]*model.Agent{own, blind}, nil)
		assert.False(t, h.fits(3))
	})

	t.Run("a scoped agent in the admin's group is charged at least the admin's reservation", func(t *testing.T) {
		sneaky := scopedAgent(2, 7, 70)
		sneaky.WorkflowMem = 1 // one byte per workflow
		h := newHostCapacity([]*model.Agent{groupedAgent(1, 8, 1), sneaky}, map[int64]int{2: 2})
		assert.False(t, h.fits(1), "its two workflows count as 2 x 8 GiB")
	})

	t.Run("an admin's scoped agents of different organizations do not bind each other", func(t *testing.T) {
		orgA := scopedAgent(2, 1, 70)
		orgB := &model.Agent{ID: 3, OwnerID: 1, OrgIDs: model.JSONSliceInt64{80}, HostMachine: "m1"}
		h := newHostCapacity([]*model.Agent{orgA, orgB}, nil)
		assert.True(t, h.fits(3), "same owner, but another organization runs it")
		sameOrgs := &model.Agent{ID: 4, OwnerID: 1, OrgIDs: model.JSONSliceInt64{70}, HostMachine: "m1"}
		h = newHostCapacity([]*model.Agent{orgA, sameOrgs}, nil)
		assert.False(t, h.fits(4))
	})

	t.Run("scoped agents of different owners do not share a group", func(t *testing.T) {
		a := scopedAgent(2, 7, 70)
		b := scopedAgent(3, 8, 80)
		h := newHostCapacity([]*model.Agent{a, b}, map[int64]int{2: 2})
		assert.False(t, h.fits(2))
		assert.True(t, h.fits(3))
	})
}

func TestHostCapacityOtherServers(t *testing.T) {
	usage := func(instance string, workflows int64) rpc.HostUsage {
		return rpc.HostUsage{Instance: instance, Workflows: workflows, Mem: workflows * 4 * gib, MilliCPUs: workflows * 1000}
	}

	t.Run("workflows of another server count against the budget", func(t *testing.T) {
		a := groupedAgent(1, 4, 1)
		a.HostInstance = "own-1"
		a.HostUsage = model.JSONSliceHostUsage{usage("other-1", 2)}
		h := newHostCapacity([]*model.Agent{a}, map[int64]int{1: 1})
		// 4 GiB here plus 8 GiB on the other server: 12 of 16 GiB.
		assert.True(t, h.fits(1))
		h.reserve(1)
		assert.False(t, h.fits(1))
	})

	t.Run("this server's own entries are not counted twice", func(t *testing.T) {
		a := groupedAgent(1, 4, 1)
		a.HostInstance = "own-1"
		b := groupedAgent(2, 4, 1)
		b.HostInstance = "own-2"
		a.HostUsage = model.JSONSliceHostUsage{usage("own-2", 3)}
		h := newHostCapacity([]*model.Agent{a, b}, map[int64]int{2: 3})
		assert.True(t, h.fits(1), "agent 2's three workflows count once: 12 of 16 GiB")
	})

	t.Run("an entry reported by several agents counts once", func(t *testing.T) {
		a := groupedAgent(1, 4, 1)
		a.HostUsage = model.JSONSliceHostUsage{usage("other-1", 1)}
		b := groupedAgent(2, 4, 1)
		b.HostUsage = model.JSONSliceHostUsage{usage("other-1", 2)}
		h := newHostCapacity([]*model.Agent{a, b}, nil)
		h.reserve(1)
		assert.True(t, h.fits(1), "8 GiB from the other server plus 4 GiB here")
		h.reserve(1)
		assert.False(t, h.fits(1))
	})

	t.Run("an idle host is not idle when another server runs on it", func(t *testing.T) {
		big := groupedAgent(1, 32, 1)
		big.HostUsage = model.JSONSliceHostUsage{usage("other-1", 1)}
		h := newHostCapacity([]*model.Agent{big}, nil)
		assert.False(t, h.fits(1))
	})

	t.Run("a scoped agent cannot hide another server's entry by claiming it", func(t *testing.T) {
		admin := groupedAgent(1, 8, 1)
		admin.HostUsage = model.JSONSliceHostUsage{usage("other-1", 2)}
		liar := scopedAgent(2, 7, 70)
		liar.HostInstance = "other-1"
		h := newHostCapacity([]*model.Agent{admin, liar}, nil)
		assert.True(t, h.fits(1), "8 of 16 GiB used by the other server")
		h.reserve(1)
		assert.False(t, h.fits(1))
	})

	t.Run("huge entries cannot overflow the budget", func(t *testing.T) {
		admin := groupedAgent(1, 8, 1)
		admin.HostUsage = model.JSONSliceHostUsage{
			{Instance: "x", Workflows: 1, Mem: math.MaxInt64, MilliCPUs: math.MaxInt64},
			{Instance: "y", Workflows: 1, Mem: math.MaxInt64, MilliCPUs: math.MaxInt64},
		}
		h := newHostCapacity([]*model.Agent{admin}, nil)
		assert.False(t, h.fits(1), "a wrapped-around sum would look like free room")
	})

	t.Run("a scoped agent cannot report usage into an admin's group", func(t *testing.T) {
		liar := scopedAgent(2, 7, 70)
		liar.HostUsage = model.JSONSliceHostUsage{usage("fake", 4)}
		h := newHostCapacity([]*model.Agent{groupedAgent(1, 8, 1), liar}, nil)
		assert.True(t, h.fits(1))
	})
}

func TestHostCapacityOver(t *testing.T) {
	agents := []*model.Agent{groupedAgent(1, 8, 2), groupedAgent(2, 8, 2)}
	assert.False(t, newHostCapacity(agents, map[int64]int{1: 1, 2: 1}).over(1), "16 of 16 GiB is within budget")
	assert.True(t, newHostCapacity(agents, map[int64]int{1: 2, 2: 1}).over(2), "24 of 16 GiB is over budget")
	big := []*model.Agent{groupedAgent(1, 32, 2)}
	assert.False(t, newHostCapacity(big, map[int64]int{1: 1}).over(1), "a single workflow is never over budget")
}

func TestHostCapacityLoad(t *testing.T) {
	h := newHostCapacity([]*model.Agent{groupedAgent(1, 4, 4), {ID: 2}}, map[int64]int{1: 1, 2: 1})
	load, grouped := h.load(1)
	assert.True(t, grouped)
	assert.InDelta(t, 0.5, load, 1e-9, "the larger of memory (4/16) and CPU (4/8)")
	assert.InDelta(t, 0.25, h.hostLoad(2, 1, 4), 1e-9, "agents outside a group fall back to slot usage")
}

func TestBackfillTracker(t *testing.T) {
	now := time.Unix(1000, 0)
	tr := backfillTracker{now: func() time.Time { return now }}

	assert.False(t, tr.blocked("1"), "first sighting starts the clock")
	now = now.Add(hostBackfillTimeout - time.Second)
	assert.False(t, tr.blocked("1"))
	now = now.Add(time.Second)
	assert.True(t, tr.blocked("1"), "waited long enough to hold the host")

	tr.prune(map[string]bool{})
	assert.False(t, tr.blocked("1"), "a pruned task starts over")
	tr.done("1")
	assert.False(t, tr.blocked("1"))
}

func TestLighterComparesHostsFirst(t *testing.T) {
	// Agent 1 has the emptier slots but sits on the fuller host.
	a := agentCandidate{agentID: 1, running: 0, capacity: 4, grouped: true, hostLoad: 0.75}
	b := agentCandidate{agentID: 2, running: 2, capacity: 4, grouped: true, hostLoad: 0.25}
	assert.True(t, lighter(b, a))
	assert.Equal(t, int64(2), pickLeastLoaded([]agentCandidate{a, b}))
	assert.Equal(t, int64(1), pickMostLoaded([]agentCandidate{a, b}))
}

// useAgents makes the mock store list the agents, replacing the empty list
// newTestDatabaseQueue sets up.
func useAgents(mockStore *mocks_store.MockStore, agents ...*model.Agent) {
	calls := mockStore.ExpectedCalls[:0]
	for _, call := range mockStore.ExpectedCalls {
		if call.Method != "AgentList" {
			calls = append(calls, call)
		}
	}
	mockStore.ExpectedCalls = calls
	mockStore.On("AgentList", mock.Anything).Return(agents, nil)
}

// TestDatabaseQueueHostBudget verifies that two agents on one host share its
// budget: with one 8 GiB workflow running on agent 10 and a 16 GiB budget,
// only one of two pending tasks may start, even though both agents poll.
func TestDatabaseQueueHostBudget(t *testing.T) {
	q, mockStore := newTestDatabaseQueue(t)
	useAgents(mockStore, groupedAgent(10, 8, 1), groupedAgent(20, 8, 1))
	q.cacheApprovalGate(&model.Task{ID: "2"})
	q.cacheApprovalGate(&model.Task{ID: "3"})

	running := &model.Task{ID: "1", Data: []byte("{}"), AgentID: 10}
	task2 := &model.Task{ID: "2", Data: []byte("{}")}
	task3 := &model.Task{ID: "3", Data: []byte("{}")}

	matchAll := func(*model.Task) (bool, int, int32) { return true, 0, 0 }
	ch10 := make(chan *model.Task, 1)
	ch20 := make(chan *model.Task, 1)
	_, c10 := testCancelCtx(t.Context())
	defer c10()
	_, c20 := testCancelCtx(t.Context())
	defer c20()
	q.pollingInstancesMu.Lock()
	q.pollingInstances["a"] = &pollingInstance{instanceID: "a", agentID: 10, filter: matchAll, response: ch10, pollTime: time.Now(), cancel: c10}
	q.pollingInstances["b"] = &pollingInstance{instanceID: "b", agentID: 20, filter: matchAll, response: ch20, pollTime: time.Now(), cancel: c20}
	q.pollingInstancesMu.Unlock()

	mockStore.EXPECT().TaskListMeta().Return([]*model.Task{running, task2, task3}, nil).Once()
	// Least-loaded picks agent 20, the agent with nothing running.
	mockStore.EXPECT().TaskAtomicAssign("2", int64(20)).Return(true, nil).Once()
	// The recount after the assignment sees the host at 16 of 16 GiB.
	mockStore.EXPECT().TaskCountAssigned().Return(map[int64]int{10: 1, 20: 1}, nil).Once()

	q.tryBatchAssignment()

	select {
	case got := <-ch20:
		assert.Equal(t, "2", got.ID)
	default:
		t.Fatal("expected task 2 to start on agent 20")
	}
	select {
	case got := <-ch10:
		t.Fatalf("task %s must wait, the host is full", got.ID)
	default:
	}
}

// TestDatabaseQueueHostBudgetUndoesRace verifies that an assignment is undone
// when another server filled the host after this pass took its snapshot.
func TestDatabaseQueueHostBudgetUndoesRace(t *testing.T) {
	q, mockStore := newTestDatabaseQueue(t)
	// An undone assignment must not load the payload.
	dropDefaultTaskGetData(mockStore)
	useAgents(mockStore, groupedAgent(10, 8, 1), groupedAgent(20, 8, 1))
	q.cacheApprovalGate(&model.Task{ID: "2"})

	task := &model.Task{ID: "2", Data: []byte("{}")}
	matchAll := func(*model.Task) (bool, int, int32) { return true, 0, 0 }
	ch := make(chan *model.Task, 1)
	_, cancel := testCancelCtx(t.Context())
	defer cancel()
	q.pollingInstancesMu.Lock()
	q.pollingInstances["a"] = &pollingInstance{instanceID: "a", agentID: 10, filter: matchAll, response: ch, pollTime: time.Now(), cancel: cancel}
	q.pollingInstancesMu.Unlock()

	mockStore.EXPECT().TaskListMeta().Return([]*model.Task{task}, nil).Once()
	mockStore.EXPECT().TaskAtomicAssign("2", int64(10)).Return(true, nil).Once()
	// Meanwhile another server started two workflows on agent 20.
	mockStore.EXPECT().TaskCountAssigned().Return(map[int64]int{10: 1, 20: 2}, nil).Once()
	mockStore.EXPECT().TaskAtomicResetOrphan("2", int64(10)).Return(true, nil).Once()

	q.tryBatchAssignment()

	select {
	case got := <-ch:
		t.Fatalf("task %s must not be delivered to a full host", got.ID)
	default:
	}
	q.pollingInstancesMu.RLock()
	_, stillPolling := q.pollingInstances["a"]
	q.pollingInstancesMu.RUnlock()
	assert.True(t, stillPolling, "the poller keeps waiting for a task that fits")
}

// TestFifoHostBudget verifies the in-memory queue shares a host budget the
// same way and starts the waiting task once a workflow on the host finishes.
func TestFifoHostBudget(t *testing.T) {
	q := newMemoryQueue(t.Context(), nil, DefaultStrategy)
	q.hostAgents = hostAgentCache{
		agents:  []*model.Agent{groupedAgent(10, 8, 1), groupedAgent(20, 8, 1)},
		fetched: time.Now().Add(time.Hour), // never refreshed during the test
	}

	matchAll := func(*model.Task) (bool, int, int32) { return true, 0, 0 }
	results := make(chan *model.Task, 4)
	poll := func(agentID int64) {
		go func() {
			task, err := q.Poll(t.Context(), agentID, matchAll)
			if err == nil {
				results <- task
			}
		}()
	}
	poll(10)
	poll(10)
	poll(20)

	for _, id := range []string{"1", "2", "3"} {
		require.NoError(t, q.Push(t.Context(), &model.Task{ID: id, DepStatus: map[string]model.StatusValue{}}))
	}

	started := map[string]bool{}
	for range 2 {
		select {
		case task := <-results:
			started[task.ID] = true
		case <-time.After(5 * time.Second):
			t.Fatal("expected two tasks to start")
		}
	}
	select {
	case task := <-results:
		t.Fatalf("task %s must wait, two 8 GiB workflows fill the 16 GiB host", task.ID)
	case <-time.After(500 * time.Millisecond):
	}
	assert.Len(t, started, 2)

	for id := range started {
		require.NoError(t, q.Done(t.Context(), id, model.StatusSuccess))
		break
	}
	select {
	case task := <-results:
		assert.False(t, started[task.ID], "the third task starts once room frees up")
	case <-time.After(5 * time.Second):
		t.Fatal("expected the waiting task to start after a workflow finished")
	}
}

func TestHostAgentCacheInvalidation(t *testing.T) {
	mockStore := mocks_store.NewMockStore(t)
	first := []*model.Agent{{ID: 1}}
	second := []*model.Agent{{ID: 1}, {ID: 2, HostGroup: "box"}}
	mockStore.On("AgentList", mock.Anything).Return(first, nil).Once()
	mockStore.On("AgentList", mock.Anything).Return(second, nil).Once()

	var c hostAgentCache
	assert.Equal(t, first, c.get(mockStore))
	assert.Equal(t, first, c.get(mockStore), "cached within the TTL")
	InvalidateHostCapacities()
	assert.Equal(t, second, c.get(mockStore), "an agent registering refreshes the cache right away")
}

func TestHostSummaries(t *testing.T) {
	assert.Nil(t, HostSummaries([]*model.Agent{{ID: 1}}, map[int64]int{1: 2}), "no host groups, no summaries")

	blind := &model.Agent{ID: 3, OwnerID: 1, HostMachine: "m1"}
	other := groupedAgent(1, 4, 1)
	other.HostInstance = "own"
	other.HostUsage = model.JSONSliceHostUsage{{Instance: "elsewhere", Workflows: 1, Mem: 2 * gib, MilliCPUs: 500}}
	agents := []*model.Agent{other, groupedAgent(2, 2, 1), blind, {ID: 4}}

	summaries := HostSummaries(agents, map[int64]int{1: 1, 2: 2, 3: 1, 4: 5})
	require.Len(t, summaries, 1)
	key := model.NewHostGroups(agents).Key(other)
	assert.Equal(t, model.HostSummary{
		Name:            "box",
		BudgetMem:       16 * gib,
		BudgetMilliCPUs: 8000,
		// 4 + 2×2 GiB of this server's agents, 4 GiB for the blind agent's
		// workflow at the group's largest reservation, 2 GiB of another server.
		UsedMem:       14 * gib,
		UsedMilliCPUs: 1000 + 2*1000 + 1000 + 500,
		Workflows:     5,
		Agents:        3,
	}, summaries[key])
}

func TestHostName(t *testing.T) {
	machine := func(hostname string) *model.Agent {
		return &model.Agent{HostGroup: "m1", HostMachine: "m1", Hostname: hostname}
	}
	tests := []struct {
		name    string
		members []*model.Agent
		want    string
	}{
		{"id from the host file", []*model.Agent{machine("ci-1"), {HostGroup: "box", HostMachine: "m1"}}, "box"},
		{"shared hostname", []*model.Agent{machine("ci-1"), machine("ci-1"), machine("")}, "ci-1"},
		{"hostnames differ", []*model.Agent{machine("ci-1"), machine("ci-2")}, ""},
		{"container hostnames", []*model.Agent{machine("3f2a9c1b7d4e"), machine("ci-1")}, "ci-1"},
		{"only container hostnames", []*model.Agent{machine("3f2a9c1b7d4e")}, ""},
		{"blind agent's hostname", []*model.Agent{{HostMachine: "m1", Hostname: "ci-1"}, machine("")}, "ci-1"},
		{"backend's hostname", []*model.Agent{machine("3f2a9c1b7d4e"), {HostGroup: "m1", HostMachine: "m1", HostMachineName: "artemis"}}, "artemis"},
		{"backend's hostname over the agents'", []*model.Agent{machine("ci-1"), {HostGroup: "m1", HostMachine: "m1", HostMachineName: "artemis"}}, "artemis"},
		{"id over the backend's hostname", []*model.Agent{{HostGroup: "m1", HostMachine: "m1", HostMachineName: "artemis"}, {HostGroup: "box", HostMachine: "m1"}}, "box"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, hostName(tt.members))
		})
	}
}
