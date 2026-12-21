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
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	mocks_store "codefloe.com/crowci/crow/v7/server/store/mocks"
)

const localAgentID = int64(30)

// newRemoteTestQueue builds a database queue whose store lists the given
// agents, with one local agent (localAgentID) polling through slots instances.
// It returns the queue, its store and the channels of the local pollers.
func newRemoteTestQueue(t *testing.T, strategy Strategy, agents []*model.Agent, slots int) (*DatabaseQueue, *mocks_store.MockStore, []chan *model.Task) {
	t.Helper()
	ctx, cancel := context.WithCancelCause(t.Context())
	t.Cleanup(func() { cancel(nil) })

	mockStore := mocks_store.NewMockStore(t)
	mockStore.On("AgentList", mock.Anything).Return(agents, nil).Maybe()
	mockStore.On("TaskGetData", mock.Anything).Return([]byte("{}"), true, nil).Maybe()

	q := &DatabaseQueue{
		ctx:              ctx,
		store:            mockStore,
		lockService:      &mockLockService{},
		instanceID:       "test-instance",
		startupTime:      time.Now(),
		cancelledTasks:   make(map[string]error),
		approvalGates:    make(map[string]approvalGate),
		pollingInstances: make(map[string]*pollingInstance),
		assignTrigger:    make(chan struct{}, 1),
		strategy:         strategy.orDefault(),
		agentFilter: func(*model.Agent) FilterFn {
			return func(*model.Task) (bool, int, int32) { return true, 0, 0 }
		},
	}

	acceptAll := func(*model.Task) (bool, int, int32) { return true, 0, 0 }
	chans := make([]chan *model.Task, slots)
	q.pollingInstancesMu.Lock()
	for i := range slots {
		_, c := testCancelCtx(t.Context())
		t.Cleanup(c)
		chans[i] = make(chan *model.Task, 1)
		id := fmt.Sprintf("local-%d", i)
		q.pollingInstances[id] = &pollingInstance{instanceID: id, agentID: localAgentID, filter: acceptAll, response: chans[i], pollTime: time.Now(), cancel: c}
	}
	q.pollingInstancesMu.Unlock()

	return q, mockStore, chans
}

func onlineAgent(id int64, capacity int32) *model.Agent {
	return &model.Agent{ID: id, Capacity: capacity, LastContact: time.Now().Unix(), WorkflowPollingHealthy: true}
}

func pendingTasks(n int) []*model.Task {
	tasks := make([]*model.Task, n)
	for i := range n {
		tasks[i] = &model.Task{ID: fmt.Sprint(i + 1)}
	}
	return tasks
}

// delivered returns the IDs of the tasks handed to the local pollers.
func delivered(chans []chan *model.Task) []string {
	var ids []string
	for _, ch := range chans {
		select {
		case task := <-ch:
			ids = append(ids, task.ID)
		default:
		}
	}
	return ids
}

// TestDatabaseQueueLeavesTasksForLighterRemoteAgents reproduces issue #1860:
// five tasks arrive on a server whose only agent has five free slots, while
// two idle agents poll another server. The local agent takes only the tasks
// it is the least-loaded choice for, the others wait for the other server.
func TestDatabaseQueueLeavesTasksForLighterRemoteAgents(t *testing.T) {
	agents := []*model.Agent{onlineAgent(10, 4), onlineAgent(20, 4), onlineAgent(localAgentID, 5)}
	q, mockStore, chans := newRemoteTestQueue(t, StrategyLeastLoaded, agents, 5)
	tasks := pendingTasks(5)
	for _, task := range tasks {
		q.cacheApprovalGate(task)
	}

	mockStore.EXPECT().TaskListMeta().Return(tasks, nil)
	// Tasks 1 and 2 go to the idle remote agents 10 and 20. Task 3 and 4 go
	// to the local agent, which is then at 2/5 and heavier than agent 10 at
	// 1/4, so task 5 waits for agent 10 too.
	mockStore.EXPECT().TaskAtomicAssign("3", localAgentID).Return(true, nil)
	mockStore.EXPECT().TaskAtomicAssign("4", localAgentID).Return(true, nil)

	q.tryBatchAssignment()

	assert.ElementsMatch(t, []string{"3", "4"}, delivered(chans))
}

// TestDatabaseQueueAssignsLocallyAfterDeferral checks that a task left for an
// agent on another server is assigned here once that server did not take it
// in time.
func TestDatabaseQueueAssignsLocallyAfterDeferral(t *testing.T) {
	agents := []*model.Agent{onlineAgent(10, 4), onlineAgent(localAgentID, 5)}
	// The local agent already runs one task, so four of its slots poll here.
	q, mockStore, chans := newRemoteTestQueue(t, StrategyLeastLoaded, agents, 4)
	now := time.Now()
	q.deferrals.now = func() time.Time { return now }
	running := &model.Task{ID: "busy", AgentID: localAgentID}
	tasks := pendingTasks(2)
	for _, task := range tasks {
		q.cacheApprovalGate(task)
	}

	mockStore.EXPECT().TaskListMeta().Return(append([]*model.Task{running}, tasks...), nil).Twice()
	// Task 1 waits for the idle agent 10. Task 2 then finds the local agent at
	// 1/5 lighter than agent 10 with task 1 reserved at 1/4.
	mockStore.EXPECT().TaskAtomicAssign("2", localAgentID).Return(true, nil).Once()

	q.tryBatchAssignment()
	assert.Equal(t, []string{"2"}, delivered(chans), "task 1 waits for agent 10")

	// The first pass delivered task 2 to the local agent; its row now says so.
	tasks[1].AgentID = localAgentID
	now = now.Add(remoteAgentDeferral)
	mockStore.EXPECT().TaskAtomicAssign("1", localAgentID).Return(true, nil).Once()

	q.tryBatchAssignment()
	assert.Equal(t, []string{"1"}, delivered(chans), "task 1 is assigned here after the deferral")
}

func TestDatabaseQueueIgnoresRemoteAgentsThatCannotTakeTheTask(t *testing.T) {
	stale := onlineAgent(10, 4)
	stale.LastContact = time.Now().Add(-time.Minute).Unix()
	cordoned := onlineAgent(11, 4)
	cordoned.NoSchedule = true
	draining := onlineAgent(12, 4)
	draining.RestartRequested = true
	full := onlineAgent(13, 1)
	unknownCapacity := onlineAgent(14, 0)
	spent := onlineAgent(15, 4)
	spent.MaxLifetimeWorkflows = 1
	spent.WorkflowsClaimed = 1
	unhealthy := onlineAgent(16, 4)
	unhealthy.WorkflowPollingHealthy = false

	agents := []*model.Agent{stale, cordoned, draining, full, unknownCapacity, spent, unhealthy, onlineAgent(localAgentID, 5)}
	q, mockStore, chans := newRemoteTestQueue(t, StrategyLeastLoaded, agents, 5)
	tasks := pendingTasks(2)
	for _, task := range tasks {
		q.cacheApprovalGate(task)
	}

	mockStore.EXPECT().TaskListMeta().Return(append([]*model.Task{{ID: "busy", AgentID: 13}}, tasks...), nil)
	mockStore.EXPECT().TaskAtomicAssign("1", localAgentID).Return(true, nil)
	mockStore.EXPECT().TaskAtomicAssign("2", localAgentID).Return(true, nil)

	q.tryBatchAssignment()

	assert.ElementsMatch(t, []string{"1", "2"}, delivered(chans))
}

func TestDatabaseQueueIgnoresRemoteAgentsRejectingTheTask(t *testing.T) {
	agents := []*model.Agent{onlineAgent(10, 4), onlineAgent(localAgentID, 5)}
	q, mockStore, chans := newRemoteTestQueue(t, StrategyLeastLoaded, agents, 5)
	q.agentFilter = func(*model.Agent) FilterFn {
		return func(*model.Task) (bool, int, int32) { return false, 0, 0 }
	}
	tasks := pendingTasks(2)
	for _, task := range tasks {
		q.cacheApprovalGate(task)
	}

	mockStore.EXPECT().TaskListMeta().Return(tasks, nil)
	mockStore.EXPECT().TaskAtomicAssign("1", localAgentID).Return(true, nil)
	mockStore.EXPECT().TaskAtomicAssign("2", localAgentID).Return(true, nil)

	q.tryBatchAssignment()

	assert.ElementsMatch(t, []string{"1", "2"}, delivered(chans))
}

// TestDatabaseQueueRemoteAgentsOnlyForLoadAwareStrategies checks that round
// robin and random keep assigning to local agents: they ignore load, so an
// agent on another server is never the better choice.
func TestDatabaseQueueRemoteAgentsOnlyForLoadAwareStrategies(t *testing.T) {
	for _, strategy := range []Strategy{StrategyRoundRobin, StrategyRandom} {
		t.Run(string(strategy), func(t *testing.T) {
			agents := []*model.Agent{onlineAgent(10, 4), onlineAgent(localAgentID, 5)}
			q, mockStore, chans := newRemoteTestQueue(t, strategy, agents, 5)
			tasks := pendingTasks(2)
			for _, task := range tasks {
				q.cacheApprovalGate(task)
			}

			mockStore.EXPECT().TaskListMeta().Return(tasks, nil)
			mockStore.EXPECT().TaskAtomicAssign("1", localAgentID).Return(true, nil)
			mockStore.EXPECT().TaskAtomicAssign("2", localAgentID).Return(true, nil)

			q.tryBatchAssignment()

			assert.ElementsMatch(t, []string{"1", "2"}, delivered(chans))
		})
	}
}

// TestDatabaseQueuePackPrefersBusierRemoteAgent checks the pack strategy
// across servers: work goes to the busier agent on the other server while it
// has a free slot, so the idle local agent can be scaled down.
func TestDatabaseQueuePackPrefersBusierRemoteAgent(t *testing.T) {
	agents := []*model.Agent{onlineAgent(10, 4), onlineAgent(localAgentID, 5)}
	q, mockStore, chans := newRemoteTestQueue(t, StrategyPack, agents, 5)
	tasks := pendingTasks(1)
	q.cacheApprovalGate(tasks[0])

	mockStore.EXPECT().TaskListMeta().Return(append([]*model.Task{{ID: "busy", AgentID: 10}}, tasks...), nil)

	q.tryBatchAssignment()

	assert.Empty(t, delivered(chans))
}

func TestDeferralTracker(t *testing.T) {
	now := time.Now()
	var tracker deferralTracker
	tracker.now = func() time.Time { return now }

	require.True(t, tracker.wait("1"))
	now = now.Add(remoteAgentDeferral - time.Second)
	assert.True(t, tracker.wait("1"))
	now = now.Add(time.Second)
	assert.False(t, tracker.wait("1"))

	tracker.done("1")
	assert.True(t, tracker.wait("1"), "a forgotten task waits again")

	tracker.prune(map[string]bool{})
	assert.Empty(t, tracker.waiting)
}
