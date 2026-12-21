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

package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	"codefloe.com/crowci/crow/v7/server/queue"
	"codefloe.com/crowci/crow/v7/server/services/lock"
	mocks_services "codefloe.com/crowci/crow/v7/server/services/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
)

// deleteRepoFixture is a repository with two pipelines: the workflow of the
// first one runs on an agent, the workflow of the second one still waits in
// the queue.
type deleteRepoFixture struct {
	store   store.Store
	user    *model.User
	repo    *model.Repo
	agent   *model.Agent
	running *model.Workflow
	waiting *model.Workflow
}

func newDeleteRepoFixture(t *testing.T, preserveDeleted bool) *deleteRepoFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)

	s, err := datastore.NewEngine(&store.Opts{
		Driver:                 "sqlite3",
		Config:                 ":memory:",
		MetricsPreserveDeleted: preserveDeleted,
	})
	require.NoError(t, err)
	require.NoError(t, s.Migrate(t.Context(), false))
	t.Cleanup(func() { _ = s.Close() })

	f := &deleteRepoFixture{
		store: s,
		user:  &model.User{Login: "alice", ForgeID: 1, ForgeRemoteID: "1", Hash: "alice"},
		agent: &model.Agent{Name: "worker", OwnerID: model.IDNotSet, Token: "token", Capacity: 1},
	}
	require.NoError(t, s.CreateUser(f.user))
	require.NoError(t, s.AgentCreate(f.agent))

	f.repo = &model.Repo{
		UserID:        f.user.ID,
		ForgeID:       1,
		ForgeRemoteID: "42",
		Owner:         "acme",
		Name:          "app",
		FullName:      "acme/app",
		IsActive:      true,
	}
	require.NoError(t, s.CreateRepo(f.repo))

	f.running = f.newWorkflow(t, model.StatusRunning)
	f.running.AgentID = f.agent.ID
	require.NoError(t, s.WorkflowUpdate(f.running))
	f.waiting = f.newWorkflow(t, model.StatusPending)

	forge := forge_mocks.NewMockForge(t)
	forge.On("Deactivate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	forge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	manager := mocks_services.NewMockManager(t)
	manager.On("ForgeFromRepo", mock.Anything).Return(forge, nil)
	manager.On("ForgeByID", mock.Anything).Return(forge, nil)

	oldManager, oldPubsub, oldQueue := server.Config.Services.Manager, server.Config.Services.Pubsub, server.Config.Services.Queue
	t.Cleanup(func() {
		server.Config.Services.Manager, server.Config.Services.Pubsub, server.Config.Services.Queue = oldManager, oldPubsub, oldQueue
	})
	server.Config.Services.Manager = manager
	server.Config.Services.Pubsub = pubsub.New()

	return f
}

// newWorkflow stores a pipeline with one workflow and one step, all in the
// given state.
func (f *deleteRepoFixture) newWorkflow(t *testing.T, state model.StatusValue) *model.Workflow {
	t.Helper()
	pl := &model.Pipeline{RepoID: f.repo.ID, Status: state, Event: model.EventPush, Branch: "main"}
	require.NoError(t, f.store.CreatePipeline(pl))
	workflow := &model.Workflow{
		PipelineID: pl.ID,
		PID:        1,
		Name:       "build",
		State:      state,
		Children: []*model.Step{{
			UUID:       fmt.Sprintf("step-of-pipeline-%d", pl.ID),
			PipelineID: pl.ID,
			PID:        2,
			PPID:       1,
			Name:       "sleep",
			State:      state,
		}},
	}
	require.NoError(t, f.store.WorkflowsCreate([]*model.Workflow{workflow}))
	return workflow
}

func (f *deleteRepoFixture) task(workflow *model.Workflow) *model.Task {
	return &model.Task{
		ID:         fmt.Sprint(workflow.ID),
		Name:       workflow.Name,
		Data:       []byte("{}"),
		PipelineID: workflow.PipelineID,
		RepoID:     f.repo.ID,
	}
}

// enqueue puts both workflows into the queue and hands the first one to the
// agent, which polls and then waits on agentQueue the way the agent RPCs do.
// The returned channel yields what the agent's wait for a cancel signal ends
// with.
func (f *deleteRepoFixture) enqueue(t *testing.T, agentQueue queue.Queue) <-chan error {
	t.Helper()
	ctx := t.Context()

	require.NoError(t, agentQueue.Push(ctx, f.task(f.running)))
	polled, err := agentQueue.Poll(ctx, f.agent.ID, func(*model.Task) (bool, int, int32) { return true, 1, 0 })
	require.NoError(t, err)
	require.NotNil(t, polled, "the agent got no task")
	require.Equal(t, fmt.Sprint(f.running.ID), polled.ID)
	require.NoError(t, agentQueue.Push(ctx, f.task(f.waiting)))

	// The memory queue tells only those of a cancel who already wait, as an
	// agent has long done by the time its repository is removed. So let the
	// wait begin before the test goes on.
	started := make(chan struct{})
	waited := make(chan error, 1)
	go func() {
		close(started)
		waited <- agentQueue.Wait(ctx, polled.ID)
	}()
	<-started
	<-time.After(10 * time.Millisecond)

	info := agentQueue.Info(ctx)
	require.Len(t, info.Running, 1)
	require.Len(t, info.Pending, 1)
	return waited
}

func (f *deleteRepoFixture) deleteRepo(t *testing.T) {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request, _ = http.NewRequestWithContext(t.Context(), http.MethodDelete, "/", nil)
	c.Set("store", f.store)
	c.Set("user", f.user)
	c.Set("repo", f.repo)

	_, err := DeleteRepo(testCtx(c), &DeleteRepoInput{RepoID: f.repo.ID, Remove: true})
	require.NoError(t, err)

	_, err = f.store.GetRepo(f.repo.ID)
	require.Error(t, err, "the repository is still there")
}

// newDatabaseQueue returns the queue of one server of an HA setup.
func newDatabaseQueue(t *testing.T, s store.Store, instanceID string) queue.Queue {
	t.Helper()
	locks := lock.NewService(s, instanceID)
	t.Cleanup(func() { _ = locks.Close() })
	q, err := queue.New(t.Context(), queue.Config{
		Backend:          queue.TypeDatabase,
		Store:            s,
		LockService:      locks,
		InstanceID:       instanceID,
		WaitPollInterval: 5 * time.Millisecond,
	})
	require.NoError(t, err)
	return q
}

// Deleting a repository must stop its work: the agent that runs one of its
// workflows is told to cancel, and nothing of the repository stays in the
// queue. Otherwise the task of a running workflow blocks its agent slot until
// the queue gives it up as a zombie, and a waiting workflow is still handed
// to an agent (issue #1788).
func TestDeleteRepo_CancelsActivePipelines(t *testing.T) {
	tests := []struct {
		name string
		// newQueues returns the queue of the server that serves the API
		// request and the queue of the server the agent is connected to.
		newQueues func(t *testing.T, s store.Store) (apiQueue, agentQueue queue.Queue)
		database  bool
	}{
		{
			name: "memory queue",
			newQueues: func(t *testing.T, s store.Store) (queue.Queue, queue.Queue) {
				q, err := queue.New(t.Context(), queue.Config{Backend: queue.TypeMemory, Store: s})
				require.NoError(t, err)
				return q, q
			},
		},
		{
			name: "database queue",
			newQueues: func(t *testing.T, s store.Store) (queue.Queue, queue.Queue) {
				q := newDatabaseQueue(t, s, "server-1")
				return q, q
			},
			database: true,
		},
		{
			name: "database queue, agent on another server",
			newQueues: func(t *testing.T, s store.Store) (queue.Queue, queue.Queue) {
				return newDatabaseQueue(t, s, "server-1"), newDatabaseQueue(t, s, "server-2")
			},
			database: true,
		},
	}

	for _, tt := range tests {
		for _, preserveDeleted := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, preserve deleted=%t", tt.name, preserveDeleted), func(t *testing.T) {
				ctx := t.Context()
				f := newDeleteRepoFixture(t, preserveDeleted)
				apiQueue, agentQueue := tt.newQueues(t, f.store)
				server.Config.Services.Queue = apiQueue
				waited := f.enqueue(t, agentQueue)

				f.deleteRepo(t)

				select {
				case err := <-waited:
					assert.ErrorIs(t, err, queue.ErrCancel, "the agent was not told to cancel the workflow")
				case <-time.After(5 * time.Second):
					assert.Fail(t, "the agent still waits for a cancel signal")
				}

				// The database queue keeps the row of a canceled task, which
				// tells the other servers about the cancel, until its leader
				// removes the stale tasks, every 30 seconds.
				if tt.database {
					_, err := f.store.TaskDeleteStale()
					require.NoError(t, err)
				}
				for _, q := range []queue.Queue{apiQueue, agentQueue} {
					info := q.Info(ctx)
					assert.Empty(t, info.Running, "the running workflow still holds its agent slot")
					assert.Empty(t, info.Pending, "the waiting workflow is still queued")
					assert.Empty(t, info.WaitingOnDeps)
					count, ok := q.RunningCount(ctx, f.agent.ID)
					require.True(t, ok)
					assert.Zero(t, count, "the running workflow still holds its agent slot")
				}

				if !preserveDeleted {
					return
				}
				// The pipelines are kept for the metrics, so they must
				// not stay active for ever.
				for _, workflow := range []*model.Workflow{f.running, f.waiting} {
					pl, err := f.store.GetPipeline(workflow.PipelineID)
					require.NoError(t, err)
					assert.Equal(t, model.StatusKilled, pl.Status)
				}
				running, err := f.store.WorkflowLoad(f.running.ID)
				require.NoError(t, err)
				assert.Equal(t, model.StatusKilled, running.State)
				waiting, err := f.store.WorkflowLoad(f.waiting.ID)
				require.NoError(t, err)
				assert.Equal(t, model.StatusSkipped, waiting.State)
			})
		}
	}
}
