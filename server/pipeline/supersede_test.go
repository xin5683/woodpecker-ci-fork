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

package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

const supersedeRef = "refs/pull/7/head"

func blockedRun(id int64, event model.WebhookEvent, ref string) *model.Pipeline {
	return &model.Pipeline{ID: id, Number: id, Event: event, Ref: ref, Status: model.StatusBlocked}
}

func TestSupersedesApproval(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		newer   *model.Pipeline
		blocked *model.Pipeline
		want    bool
	}{
		{
			name:    "new commit replaces an older run",
			newer:   &model.Pipeline{ID: 5, Number: 5, Event: model.EventPull, Ref: supersedeRef},
			blocked: blockedRun(3, model.EventPull, supersedeRef),
			want:    true,
		},
		{
			name:    "new commit replaces an older edit run",
			newer:   &model.Pipeline{ID: 5, Number: 5, Event: model.EventPull, Ref: supersedeRef},
			blocked: blockedRun(3, model.EventPullEdited, supersedeRef),
			want:    true,
		},
		{
			name:    "edit replaces an older edit run",
			newer:   &model.Pipeline{ID: 5, Number: 5, Event: model.EventPullEdited, Ref: supersedeRef},
			blocked: blockedRun(3, model.EventPullEdited, supersedeRef),
			want:    true,
		},
		{
			name:    "edit keeps the run for the code",
			newer:   &model.Pipeline{ID: 5, Number: 5, Event: model.EventPullEdited, Ref: supersedeRef},
			blocked: blockedRun(3, model.EventPull, supersedeRef),
			want:    false,
		},
		{
			name:    "merge replaces every run before the pipeline exists",
			newer:   &model.Pipeline{Event: model.EventPullMerged, Ref: supersedeRef},
			blocked: blockedRun(3, model.EventPull, supersedeRef),
			want:    true,
		},
		{
			name:    "close replaces every run",
			newer:   &model.Pipeline{Event: model.EventPullClosed, Ref: supersedeRef},
			blocked: blockedRun(3, model.EventPullEdited, supersedeRef),
			want:    true,
		},
		{
			name:    "other pull request is kept",
			newer:   &model.Pipeline{ID: 5, Number: 5, Event: model.EventPull, Ref: supersedeRef},
			blocked: blockedRun(3, model.EventPull, "refs/pull/8/head"),
			want:    false,
		},
		{
			name:    "newer run is kept",
			newer:   &model.Pipeline{ID: 5, Number: 5, Event: model.EventPull, Ref: supersedeRef},
			blocked: blockedRun(6, model.EventPull, supersedeRef),
			want:    false,
		},
		{
			name:    "self is kept",
			newer:   blockedRun(5, model.EventPull, supersedeRef),
			blocked: blockedRun(5, model.EventPull, supersedeRef),
			want:    false,
		},
		{
			name:    "running run is kept",
			newer:   &model.Pipeline{ID: 5, Number: 5, Event: model.EventPull, Ref: supersedeRef},
			blocked: &model.Pipeline{ID: 3, Number: 3, Event: model.EventPull, Ref: supersedeRef, Status: model.StatusRunning},
			want:    false,
		},
		{
			name:    "push is never superseded",
			newer:   &model.Pipeline{ID: 5, Number: 5, Event: model.EventPush, Ref: "refs/heads/main"},
			blocked: blockedRun(3, model.EventPush, "refs/heads/main"),
			want:    false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, supersedesApproval(tt.newer, tt.blocked))
		})
	}
}

func TestCancelSupersededApprovals(t *testing.T) {
	// Not parallel: Cancel publishes through the global server.Config.
	originalPubsub := server.Config.Services.Pubsub
	server.Config.Services.Pubsub = pubsub.New()
	t.Cleanup(func() { server.Config.Services.Pubsub = originalPubsub })

	repo := &model.Repo{ID: 1, FullName: "test/repo"}
	user := &model.User{ID: 1, Login: "testuser"}

	stale := blockedRun(3, model.EventPull, supersedeRef)
	otherPR := blockedRun(4, model.EventPull, "refs/pull/8/head")
	newer := blockedRun(5, model.EventPull, supersedeRef)

	staleStep := &model.Step{ID: 30, State: model.StatusBlocked}
	staleWorkflow := &model.Workflow{ID: 3, PipelineID: 3, State: model.StatusBlocked, Children: []*model.Step{staleStep}}

	mockStore := new(store_mocks.MockStore)
	mockStore.On("GetActivePipelineList", repo).Return([]*model.Pipeline{newer, otherPR, stale}, nil)
	mockStore.On("WorkflowGetTree", mock.MatchedBy(func(p *model.Pipeline) bool { return p.ID == stale.ID })).
		Return([]*model.Workflow{staleWorkflow}, nil)

	var updated []*model.Pipeline
	mockStore.On("UpdatePipeline", mock.AnythingOfType("*model.Pipeline")).Run(func(args mock.Arguments) {
		p, ok := args.Get(0).(*model.Pipeline)
		require.True(t, ok)
		updated = append(updated, p)
	}).Return(nil)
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
	mockForge.On("Status", mock.Anything, user, repo, mock.Anything, mock.Anything).Return(nil).Maybe()

	cancelSupersededApprovals(t.Context(), mockForge, mockStore, newer, repo, user)

	require.Len(t, updated, 1, "only the stale run of the same pull request is canceled")
	assert.Equal(t, stale.ID, updated[0].ID)
	assert.Equal(t, model.StatusKilled, updated[0].Status)
	assert.Equal(t, model.StatusSkipped, wfStates[staleWorkflow.ID])
	assert.Equal(t, model.StatusSkipped, stepStates[staleStep.ID])
	mockStore.AssertExpectations(t)
}
