// Copyright 2025 Woodpecker Authors
// Copyright 2025 Crow CI Authors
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

package pipeline

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/logging"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	"codefloe.com/crowci/crow/v7/server/queue"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func TestCancelWorkflow(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	repo := &model.Repo{ID: 1, FullName: "test/repo"}
	user := &model.User{ID: 1, Login: "testuser"}

	t.Run("successful cancel running workflow", func(t *testing.T) {
		// Setup
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusRunning,
		}

		preparingStep := &model.Step{ID: 10, State: model.StatusPreparing}
		workflow1 := &model.Workflow{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusRunning,
			Children:   []*model.Step{preparingStep},
		}

		workflow2 := &model.Workflow{
			ID:         2,
			PipelineID: 1,
			State:      model.StatusPending,
			Children:   []*model.Step{},
		}

		workflows := []*model.Workflow{workflow1, workflow2}

		// Mock store
		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil) // Called twice
		mockStore.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Return(nil)
		var updatedStepState model.StatusValue
		mockStore.On("StepUpdate", mock.AnythingOfType("*model.Step")).Run(func(args mock.Arguments) {
			step, ok := args.Get(0).(*model.Step)
			require.True(t, ok)
			updatedStepState = step.State
		}).Return(nil)
		mockStore.On("UpdatePipeline", pipeline).Return(nil).Maybe() // May be called if all workflows complete

		// Mock forge
		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		// Mock queue
		originalQueue := server.Config.Services.Queue
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Error", ctx, "1", queue.ErrCancel).Return(nil)
		server.Config.Services.Queue = mockQueue
		defer func() { server.Config.Services.Queue = originalQueue }()

		// Mock pubsub
		originalPubsub := server.Config.Services.Pubsub
		server.Config.Services.Pubsub = pubsub.New()
		defer func() { server.Config.Services.Pubsub = originalPubsub }()

		// Record the closed log streams
		originalLogs := server.Config.Services.Logs
		logs := &closeRecordingLog{}
		server.Config.Services.Logs = logs
		defer func() { server.Config.Services.Logs = originalLogs }()

		// Execute
		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 1)

		// Assert
		assert.NoError(t, err)
		assert.Equal(t, model.StatusKilled, updatedStepState)
		// a gone agent never closes the stream of the killed step
		assert.Equal(t, []int64{preparingStep.ID}, logs.closed)
		mockStore.AssertExpectations(t)
		mockQueue.AssertExpectations(t)
		// The other workflow keeps running, so the canceled one's status is
		// reported at once.
		mockForge.AssertCalled(t, "Status", ctx, user, repo, pipeline,
			mock.MatchedBy(func(w *model.Workflow) bool { return w.ID == 1 }))
	})

	t.Run("successful cancel pending workflow", func(t *testing.T) {
		// Setup
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusPending,
		}

		workflow1 := &model.Workflow{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusPending,
			Children:   []*model.Step{},
		}

		workflows := []*model.Workflow{workflow1}

		// Mock store
		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil) // Called twice
		mockStore.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Return(nil)

		// Mock forge
		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		// Mock queue
		originalQueue := server.Config.Services.Queue
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Evict", ctx, "1").Return(nil)
		mockQueue.On("Error", ctx, "1", queue.ErrCancel).Return(nil)
		server.Config.Services.Queue = mockQueue
		defer func() { server.Config.Services.Queue = originalQueue }()

		// Mock pubsub
		originalPubsub := server.Config.Services.Pubsub
		server.Config.Services.Pubsub = pubsub.New()
		defer func() { server.Config.Services.Pubsub = originalPubsub }()

		// Execute
		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 1)

		// Assert
		assert.NoError(t, err)
		mockStore.AssertExpectations(t)
		mockQueue.AssertExpectations(t)
	})

	t.Run("workflow not found", func(t *testing.T) {
		// Setup
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusRunning,
		}

		workflows := []*model.Workflow{}

		// Mock store
		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil)

		// Mock forge
		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		// Execute
		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 999)

		// Assert
		assert.Error(t, err)
		assert.IsType(t, &ErrNotFound{}, err)
		assert.Contains(t, err.Error(), "Workflow with ID 999 not found in pipeline")
	})

	t.Run("workflow already completed", func(t *testing.T) {
		// Setup
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusRunning,
		}

		workflow := &model.Workflow{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusSuccess,
			Children:   []*model.Step{},
		}

		workflows := []*model.Workflow{workflow}

		// Mock store
		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil)

		// Mock forge
		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		// Execute
		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 1)

		// Assert
		assert.Error(t, err)
		assert.IsType(t, &ErrBadRequest{}, err)
		assert.Contains(t, err.Error(), "Cannot cancel a workflow with status success")
	})

	t.Run("non-cancellable workflow on terminal pipeline", func(t *testing.T) {
		// Even with the ghost-workflow allowance for terminal pipelines,
		// we still must not let users cancel a workflow that has already
		// reached a terminal state itself. The workflow-level check is
		// the only safety guard for this.
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusSuccess,
		}

		workflow := &model.Workflow{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusSuccess,
			Children:   []*model.Step{},
		}

		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return([]*model.Workflow{workflow}, nil)

		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 1)

		assert.Error(t, err)
		assert.IsType(t, &ErrBadRequest{}, err)
		assert.Contains(t, err.Error(), "Cannot cancel a workflow with status success")
	})

	t.Run("store error getting workflows", func(t *testing.T) {
		// Setup
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusRunning,
		}

		// Mock store
		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(nil, errors.New("database error"))

		// Mock forge
		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		// Execute
		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 1)

		// Assert
		assert.Error(t, err)
		assert.IsType(t, &ErrNotFound{}, err)
		assert.Contains(t, err.Error(), "database error")
	})

	t.Run("cancel workflow with pending steps", func(t *testing.T) {
		// Setup
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusPending,
		}

		step := &model.Step{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusPending,
		}

		workflow := &model.Workflow{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusPending,
			Children:   []*model.Step{step},
		}

		workflows := []*model.Workflow{workflow}

		// Mock store
		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil) // Called twice
		mockStore.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Return(nil)
		mockStore.On("StepUpdate", mock.AnythingOfType("*model.Step")).Return(nil)

		// Mock forge
		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		// Mock queue
		originalQueue := server.Config.Services.Queue
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Evict", ctx, "1").Return(nil)
		mockQueue.On("Error", ctx, "1", queue.ErrCancel).Return(nil)
		server.Config.Services.Queue = mockQueue
		defer func() { server.Config.Services.Queue = originalQueue }()

		// Mock pubsub
		originalPubsub := server.Config.Services.Pubsub
		server.Config.Services.Pubsub = pubsub.New()
		defer func() { server.Config.Services.Pubsub = originalPubsub }()

		// Execute
		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 1)

		// Assert
		assert.NoError(t, err)
		mockStore.AssertExpectations(t)
		mockQueue.AssertExpectations(t)
	})

	t.Run("update pipeline status when all workflows completed", func(t *testing.T) {
		// Setup
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusRunning,
		}

		workflow1 := &model.Workflow{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusRunning,
			Children:   []*model.Step{},
		}

		workflow2 := &model.Workflow{
			ID:         2,
			PipelineID: 1,
			State:      model.StatusSuccess,
			Children:   []*model.Step{},
		}

		// After cancellation, workflow1 becomes killed
		workflow1Killed := &model.Workflow{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusKilled,
			Children:   []*model.Step{},
		}

		workflowsBefore := []*model.Workflow{workflow1, workflow2}
		workflowsAfter := []*model.Workflow{workflow1Killed, workflow2}

		// Mock store
		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflowsBefore, nil)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflowsAfter, nil)
		mockStore.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Return(nil)
		mockStore.On("UpdatePipeline", pipeline).Return(nil).Maybe() // May be called if all workflows complete

		// Mock forge
		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		// Mock queue
		originalQueue := server.Config.Services.Queue
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Error", ctx, "1", queue.ErrCancel).Return(nil)
		server.Config.Services.Queue = mockQueue
		defer func() { server.Config.Services.Queue = originalQueue }()

		// Mock pubsub
		originalPubsub := server.Config.Services.Pubsub
		server.Config.Services.Pubsub = pubsub.New()
		defer func() { server.Config.Services.Pubsub = originalPubsub }()

		// Execute
		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 1)

		// Assert
		assert.NoError(t, err)
		mockStore.AssertExpectations(t)
		mockQueue.AssertExpectations(t)
	})

	t.Run("cancel ghost workflow on already-killed pipeline", func(t *testing.T) {
		// Reproduces the autoscaler scenario: a previous Cancel() (or
		// cancelPreviousPipelines()) marked the pipeline as killed and sent
		// queue.Error to the running workflow, but the autoscaler-provisioned
		// agent never acked the cancel signal (agent died, was reaped during
		// scale-down, etc.). The workflow stays in "running" state in DB while
		// the pipeline is already killed. The UI keeps showing the cancel
		// button (it's gated on workflow state, not pipeline state). The user
		// must be able to clean up the ghost workflow.
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusKilled,
		}

		ghostWorkflow := &model.Workflow{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusRunning,
			Children:   []*model.Step{},
		}

		workflows := []*model.Workflow{ghostWorkflow}

		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil)
		mockStore.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Return(nil)
		// Pipeline is already in a terminal state, so no UpdatePipeline expected
		// (we don't downgrade or refresh terminal pipeline status).

		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		originalQueue := server.Config.Services.Queue
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Error", ctx, "1", queue.ErrCancel).Return(nil)
		server.Config.Services.Queue = mockQueue
		defer func() { server.Config.Services.Queue = originalQueue }()

		originalPubsub := server.Config.Services.Pubsub
		server.Config.Services.Pubsub = pubsub.New()
		defer func() { server.Config.Services.Pubsub = originalPubsub }()

		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 1)

		assert.NoError(t, err)
		mockStore.AssertExpectations(t)
		mockQueue.AssertExpectations(t)
	})

	t.Run("queue error handling", func(t *testing.T) {
		// Setup
		pipeline := &model.Pipeline{
			ID:     1,
			RepoID: 1,
			Status: model.StatusRunning,
		}

		workflow := &model.Workflow{
			ID:         1,
			PipelineID: 1,
			State:      model.StatusRunning,
			Children:   []*model.Step{},
		}

		workflows := []*model.Workflow{workflow}

		// Mock store
		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil) // Called twice
		mockStore.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Return(nil)

		// Mock forge
		mockForge := new(forge_mocks.MockForge)
		mockForge.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		// Mock queue with error
		originalQueue := server.Config.Services.Queue
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Error", ctx, "1", queue.ErrCancel).Return(errors.New("queue error"))
		server.Config.Services.Queue = mockQueue
		defer func() { server.Config.Services.Queue = originalQueue }()

		// Mock pubsub
		originalPubsub := server.Config.Services.Pubsub
		server.Config.Services.Pubsub = pubsub.New()
		defer func() { server.Config.Services.Pubsub = originalPubsub }()

		// Execute
		err := CancelWorkflow(ctx, mockForge, mockStore, repo, user, pipeline, 1)

		// Assert - should still succeed despite queue error (errors are logged but don't fail the operation)
		assert.NoError(t, err)
		mockStore.AssertExpectations(t)
		mockQueue.AssertExpectations(t)
	})
}

func TestCancel(t *testing.T) {
	// Not parallel: mutates the global server.Config.Services.Queue, which would
	// race with the parallel TestCancelWorkflow.
	ctx := t.Context()
	repo := &model.Repo{ID: 1, FullName: "test/repo"}
	user := &model.User{ID: 1, Login: "testuser"}

	// A superseded/canceled pipeline must deterministically resolve to
	// StatusKilled: running workflows and their running steps are marked killed
	// immediately rather than waiting for the agent to ack the cancel signal.
	t.Run("running workflow and step are killed, pending are skipped", func(t *testing.T) {
		runningStep := &model.Step{ID: 10, State: model.StatusRunning}
		pendingStep := &model.Step{ID: 20, State: model.StatusPending}
		preparingStep := &model.Step{ID: 30, State: model.StatusPreparing}
		runningWorkflow := &model.Workflow{ID: 1, PipelineID: 1, State: model.StatusRunning, Children: []*model.Step{runningStep, preparingStep}}
		pendingWorkflow := &model.Workflow{ID: 2, PipelineID: 1, State: model.StatusPending, Children: []*model.Step{pendingStep}}
		workflows := []*model.Workflow{runningWorkflow, pendingWorkflow}

		pipeline := &model.Pipeline{ID: 1, RepoID: 1, Status: model.StatusRunning}

		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil)
		mockStore.On("UpdatePipeline", mock.AnythingOfType("*model.Pipeline")).Return(nil)

		wfStates := map[int64]model.StatusValue{}
		mockStore.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Run(func(args mock.Arguments) {
			wf, ok := args.Get(0).(*model.Workflow)
			require.True(t, ok)
			wfStates[wf.ID] = wf.State
		}).Return(nil)

		stepStates := map[int64]model.StatusValue{}
		mockStore.On("StepUpdate", mock.AnythingOfType("*model.Step")).Run(func(args mock.Arguments) {
			st, ok := args.Get(0).(*model.Step)
			require.True(t, ok)
			stepStates[st.ID] = st.State
		}).Return(nil)

		mockForge := new(forge_mocks.MockForge)

		originalQueue := server.Config.Services.Queue
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("EvictAtOnce", ctx, []string{"2"}).Return(nil)
		mockQueue.On("ErrorAtOnce", ctx, []string{"2"}, queue.ErrCancel).Return(nil)
		mockQueue.On("ErrorAtOnce", ctx, []string{"1"}, queue.ErrCancel).Return(nil)
		server.Config.Services.Queue = mockQueue
		defer func() { server.Config.Services.Queue = originalQueue }()

		originalPubsub := server.Config.Services.Pubsub
		server.Config.Services.Pubsub = pubsub.New()
		defer func() { server.Config.Services.Pubsub = originalPubsub }()

		err := Cancel(ctx, mockForge, mockStore, repo, user, pipeline)

		assert.NoError(t, err)
		assert.Equal(t, model.StatusKilled, wfStates[1], "running workflow should be killed")
		assert.Equal(t, model.StatusSkipped, wfStates[2], "pending workflow should be skipped")
		assert.Equal(t, model.StatusKilled, stepStates[10], "running step should be killed")
		assert.Equal(t, model.StatusSkipped, stepStates[20], "pending step should be skipped")
		assert.Equal(t, model.StatusKilled, stepStates[30], "preparing step should be killed")
		mockQueue.AssertExpectations(t)
	})

	// A workflow behind an approval gate of a started pipeline waits in the
	// queue, so canceling evicts it and marks it skipped.
	t.Run("gated workflow of a running pipeline is evicted and skipped", func(t *testing.T) {
		gatedStep := &model.Step{ID: 40, State: model.StatusBlocked}
		gatedWorkflow := &model.Workflow{ID: 4, PipelineID: 1, State: model.StatusBlocked, Children: []*model.Step{gatedStep}}
		pipeline := &model.Pipeline{ID: 1, RepoID: 1, Status: model.StatusRunning}

		mockStore := new(store_mocks.MockStore)
		mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return([]*model.Workflow{gatedWorkflow}, nil)
		mockStore.On("UpdatePipeline", mock.AnythingOfType("*model.Pipeline")).Return(nil)
		var wfState, stepState model.StatusValue
		mockStore.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Run(func(args mock.Arguments) {
			wf, ok := args.Get(0).(*model.Workflow)
			require.True(t, ok)
			wfState = wf.State
		}).Return(nil)
		mockStore.On("StepUpdate", mock.AnythingOfType("*model.Step")).Run(func(args mock.Arguments) {
			st, ok := args.Get(0).(*model.Step)
			require.True(t, ok)
			stepState = st.State
		}).Return(nil)

		originalQueue := server.Config.Services.Queue
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("EvictAtOnce", ctx, []string{"4"}).Return(nil)
		mockQueue.On("ErrorAtOnce", ctx, []string{"4"}, queue.ErrCancel).Return(nil)
		server.Config.Services.Queue = mockQueue
		defer func() { server.Config.Services.Queue = originalQueue }()

		originalPubsub := server.Config.Services.Pubsub
		server.Config.Services.Pubsub = pubsub.New()
		defer func() { server.Config.Services.Pubsub = originalPubsub }()

		require.NoError(t, Cancel(ctx, new(forge_mocks.MockForge), mockStore, repo, user, pipeline))
		assert.Equal(t, model.StatusSkipped, wfState)
		assert.Equal(t, model.StatusSkipped, stepState)
		mockQueue.AssertExpectations(t)
	})

	// A canceled pipeline can no longer be approved, so work that waits for
	// approval is skipped like pending work. Only a workflow that waits at a
	// gate of its own has a task in the queue: nothing of a pipeline that
	// waits as a whole was queued, and nothing of it is evicted.
	t.Run("blocked workflows and steps are skipped", func(t *testing.T) {
		tests := []struct {
			name     string
			status   model.StatusValue
			workflow *model.Workflow
			evicted  bool
		}{
			{
				name: "a pipeline that waits as a whole", status: model.StatusBlocked,
				workflow: &model.Workflow{ID: 1, PipelineID: 1, State: model.StatusBlocked, Children: []*model.Step{{ID: 10, State: model.StatusBlocked}}},
			},
			{
				name: "a workflow that waits at a gate of its own", status: model.StatusBlocked,
				workflow: &model.Workflow{
					ID: 1, PipelineID: 1, State: model.StatusBlocked, RequiresApproval: true, ApprovalState: model.ApprovalPending,
					Children: []*model.Step{{ID: 10, State: model.StatusPending}},
				},
				evicted: true,
			},
		}
		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				pipeline := &model.Pipeline{ID: 1, RepoID: 1, Status: test.status}

				mockStore := new(store_mocks.MockStore)
				mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return([]*model.Workflow{test.workflow}, nil)
				mockStore.On("UpdatePipeline", mock.AnythingOfType("*model.Pipeline")).Return(nil)
				var updated *model.Workflow
				mockStore.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Run(func(args mock.Arguments) {
					wf, ok := args.Get(0).(*model.Workflow)
					require.True(t, ok)
					updated = wf
				}).Return(nil)
				stepStates := map[int64]model.StatusValue{}
				mockStore.On("StepUpdate", mock.AnythingOfType("*model.Step")).Run(func(args mock.Arguments) {
					st, ok := args.Get(0).(*model.Step)
					require.True(t, ok)
					stepStates[st.ID] = st.State
				}).Return(nil)

				originalQueue := server.Config.Services.Queue
				mockQueue := new(queue_mocks.MockQueue)
				if test.evicted {
					mockQueue.On("EvictAtOnce", ctx, []string{"1"}).Return(nil)
					mockQueue.On("ErrorAtOnce", ctx, []string{"1"}, queue.ErrCancel).Return(nil)
				}
				server.Config.Services.Queue = mockQueue
				defer func() { server.Config.Services.Queue = originalQueue }()

				originalPubsub := server.Config.Services.Pubsub
				server.Config.Services.Pubsub = pubsub.New()
				defer func() { server.Config.Services.Pubsub = originalPubsub }()

				require.NoError(t, Cancel(ctx, new(forge_mocks.MockForge), mockStore, repo, user, pipeline))
				require.NotNil(t, updated)
				assert.Equal(t, model.StatusSkipped, updated.State)
				assert.Equal(t, model.ApprovalNone, updated.ApprovalState, "no gate stays open")
				assert.Equal(t, model.StatusSkipped, stepStates[10])
				if test.evicted {
					mockStore.On("WorkflowLoad", updated.ID).Return(updated, nil)
					assert.ErrorIs(t, ApproveWorkflow(ctx, mockStore, mockQueue, user, updated.ID, ""), ErrApprovalNotPending)
					assert.ErrorIs(t, DeclineWorkflow(ctx, mockStore, mockQueue, user, updated.ID, ""), ErrApprovalNotPending)
				}
				mockQueue.AssertExpectations(t)
			})
		}
	})
}

// The queue activates a gate asynchronously. Hold that callback until Cancel
// has evicted the task and persisted the skipped workflow.
func TestCancelBeforeGateActivation(t *testing.T) {
	ctx := t.Context()
	db, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })
	require.NoError(t, db.Migrate(ctx, true))
	user := &model.User{Login: "owner", Hash: "owner-hash", ForgeID: 1}
	require.NoError(t, db.CreateUser(user))
	repo := &model.Repo{Name: "repo", Owner: "owner", FullName: "owner/repo", UserID: user.ID, ForgeID: 1, ForgeRemoteID: "1"}
	require.NoError(t, db.CreateRepo(repo))
	pl := &model.Pipeline{RepoID: repo.ID, Status: model.StatusRunning}
	require.NoError(t, db.CreatePipeline(pl))
	wf := &model.Workflow{PipelineID: pl.ID, PID: 1, Name: "apply", State: model.StatusPending, RequiresApproval: true}
	require.NoError(t, db.WorkflowsCreate([]*model.Workflow{wf}))
	forge, cleanup := withApprovalPublishServices(t, repo)
	defer cleanup()
	q := queue.NewMemoryQueue(ctx, nil)
	previous := server.Config.Services.Queue
	server.Config.Services.Queue = q
	defer func() { server.Config.Services.Queue = previous }()
	started := make(chan struct{})
	resume := make(chan struct{})
	done := make(chan error, 1)
	q.SetBlockOnApprovalHook(func(ctx context.Context, _ string) {
		close(started)
		select {
		case <-resume:
		case <-ctx.Done():
			return
		}
		done <- BlockOnApproval(ctx, db, q, wf.ID, time.Hour)
	})
	require.NoError(t, q.Push(ctx, &model.Task{ID: strconv.FormatInt(wf.ID, 10), RequiresApproval: true, Data: []byte("{}")}))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("gate callback did not start")
	}
	require.NoError(t, Cancel(ctx, forge, db, repo, user, pl))
	close(resume)
	require.NoError(t, <-done)

	// A gate that opened just before cancellation may still have a stale
	// pipeline status to publish.
	pl.Status = model.StatusBlocked
	require.ErrorIs(t, db.UpdatePipelineApprovalStatus(pl), types.RecordNotExist)

	got, err := db.WorkflowLoad(wf.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusSkipped, got.State)
	assert.Equal(t, model.ApprovalNone, got.ApprovalState)
	current, err := db.GetPipeline(pl.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusKilled, current.Status)
}

// closeRecordingLog records the steps whose log stream was closed.
type closeRecordingLog struct {
	closed []int64
}

func (l *closeRecordingLog) Open(context.Context, int64) error { return nil }

func (l *closeRecordingLog) Write(context.Context, int64, []*model.LogEntry) error { return nil }

func (l *closeRecordingLog) Tail(context.Context, int64, logging.LogChan) error { return nil }

func (l *closeRecordingLog) Close(_ context.Context, stepID int64) error {
	l.closed = append(l.closed, stepID)
	return nil
}
