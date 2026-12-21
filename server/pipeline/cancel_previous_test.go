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
	"errors"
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

const (
	olderCommit = "1111111111111111111111111111111111111111"
	headCommit  = "2222222222222222222222222222222222222222"
)

func pushRun(number int64, commit string, status model.StatusValue) *model.Pipeline {
	return &model.Pipeline{
		ID: number, Number: number, Event: model.EventPush, Status: status,
		Branch: "main", Ref: "refs/heads/main", Commit: commit,
	}
}

func pullRun(number int64, commit string, status model.StatusValue, fromFork bool) *model.Pipeline {
	return &model.Pipeline{
		ID: number, Number: number, Event: model.EventPull, Status: status,
		Branch: "main", Ref: "refs/pull/7/head", Refspec: "feature:main", Commit: commit, FromFork: fromFork,
	}
}

func TestCancelPreviousPipelines(t *testing.T) {
	// Not parallel: Cancel publishes through the global server.Config.
	originalPubsub := server.Config.Services.Pubsub
	server.Config.Services.Pubsub = pubsub.New()
	t.Cleanup(func() { server.Config.Services.Pubsub = originalPubsub })

	restart := pushRun(3, olderCommit, model.StatusPending)
	restart.Parent = 1

	tests := []struct {
		name string
		// The pipeline that starts, and the other active pipelines.
		starting *model.Pipeline
		active   []*model.Pipeline
		// The branch the forge is asked for, and its answer. The forge must
		// not be asked when the branch is empty.
		askedBranch string
		head        string
		headErr     error
		wantKilled  []int64
	}{
		{
			// Two pushes in quick succession whose hooks are handled in the
			// other order: the pipeline of the head commit exists first.
			name:        "push of an older commit keeps the pipeline of the head commit",
			starting:    pushRun(2, olderCommit, model.StatusPending),
			active:      []*model.Pipeline{pushRun(1, headCommit, model.StatusRunning)},
			askedBranch: "main",
			head:        headCommit,
		},
		{
			name:     "push of the head commit cancels the others, whatever their number",
			starting: pushRun(2, headCommit, model.StatusPending),
			active: []*model.Pipeline{
				pushRun(1, olderCommit, model.StatusRunning),
				pushRun(3, olderCommit, model.StatusPending),
			},
			askedBranch: "main",
			head:        headCommit,
			wantKilled:  []int64{1, 3},
		},
		{
			name:        "restart of an older commit keeps the pipeline of the head commit",
			starting:    restart,
			active:      []*model.Pipeline{pushRun(2, headCommit, model.StatusRunning)},
			askedBranch: "main",
			head:        headCommit,
		},
		{
			name:        "nothing is canceled when the forge does not return the head",
			starting:    pushRun(2, headCommit, model.StatusPending),
			active:      []*model.Pipeline{pushRun(1, olderCommit, model.StatusRunning)},
			askedBranch: "main",
			headErr:     errors.New("forge is down"),
		},
		{
			name:     "the forge is not asked when there is nothing to cancel",
			starting: pushRun(2, headCommit, model.StatusPending),
			active: []*model.Pipeline{
				{ID: 1, Number: 1, Event: model.EventPush, Status: model.StatusRunning, Branch: "other", Commit: olderCommit},
				pullRun(3, olderCommit, model.StatusRunning, false),
			},
		},
		{
			name:        "pull request of an older commit keeps the pipeline of the head commit",
			starting:    pullRun(2, olderCommit, model.StatusPending, false),
			active:      []*model.Pipeline{pullRun(1, headCommit, model.StatusRunning, false)},
			askedBranch: "feature",
			head:        headCommit,
		},
		{
			// Bitbucket sends the first 12 characters of the commit hash.
			name:        "pull request of the head commit cancels the others, also with an abbreviated commit",
			starting:    pullRun(2, headCommit[:12], model.StatusPending, false),
			active:      []*model.Pipeline{pullRun(1, olderCommit[:12], model.StatusRunning, false)},
			askedBranch: "feature",
			head:        headCommit,
			wantKilled:  []int64{1},
		},
		{
			// The head branch is in the fork, so the forge cannot be asked.
			name:       "pull request from a fork cancels the others as before",
			starting:   pullRun(2, olderCommit, model.StatusPending, true),
			active:     []*model.Pipeline{pullRun(1, headCommit, model.StatusRunning, true)},
			wantKilled: []int64{1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &model.Repo{
				ID:                           1,
				FullName:                     "test/repo",
				CancelPreviousPipelineEvents: []model.WebhookEvent{model.EventPush, model.EventPull},
			}
			user := &model.User{ID: 1, Login: "testuser"}

			mockStore := new(store_mocks.MockStore)
			mockStore.On("GetActivePipelineList", repo).Return(append([]*model.Pipeline{tt.starting}, tt.active...), nil)
			mockStore.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return([]*model.Workflow{}, nil).Maybe()

			var killed []int64
			mockStore.On("UpdatePipeline", mock.AnythingOfType("*model.Pipeline")).Run(func(args mock.Arguments) {
				p, ok := args.Get(0).(*model.Pipeline)
				require.True(t, ok)
				if p.Status == model.StatusKilled {
					killed = append(killed, p.Number)
				}
			}).Return(nil).Maybe()

			mockForge := new(forge_mocks.MockForge)
			mockForge.On("Status", mock.Anything, user, repo, mock.Anything, mock.Anything).Return(nil).Maybe()
			if tt.askedBranch != "" {
				var head *model.Commit
				if tt.headErr == nil {
					head = &model.Commit{SHA: tt.head}
				}
				mockForge.On("BranchHead", mock.Anything, user, repo, tt.askedBranch).Return(head, tt.headErr).Once()
			}

			require.NoError(t, cancelPreviousPipelines(t.Context(), mockForge, mockStore, tt.starting, repo, user))

			assert.ElementsMatch(t, tt.wantKilled, killed)
			mockForge.AssertExpectations(t)
			if tt.askedBranch == "" {
				mockForge.AssertNotCalled(t, "BranchHead", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}

func TestSameContext(t *testing.T) {
	t.Parallel()

	tag := func(name string) *model.Pipeline {
		return &model.Pipeline{Event: model.EventTag, Branch: "main", Ref: "refs/tags/" + name}
	}
	deploy := func(target, task string) *model.Pipeline {
		return &model.Pipeline{Event: model.EventDeploy, Branch: "main", Ref: "refs/heads/main", DeployTo: target, DeployTask: task}
	}
	pull := func(ref, refspec string) *model.Pipeline {
		return &model.Pipeline{Event: model.EventPull, Branch: "main", Ref: ref, Refspec: refspec}
	}

	tests := []struct {
		name     string
		starting *model.Pipeline
		active   *model.Pipeline
		want     bool
	}{
		{"push to the same branch", pushRun(2, headCommit, model.StatusPending), pushRun(1, olderCommit, model.StatusRunning), true},
		{"push to another branch", pushRun(2, headCommit, model.StatusPending), &model.Pipeline{Event: model.EventPush, Branch: "other"}, false},
		{"another event", tag("v1.0.0"), &model.Pipeline{Event: model.EventPush, Branch: "main", Ref: "refs/tags/v1.0.0"}, false},
		{"the same tag", tag("v1.0.0"), tag("v1.0.0"), true},
		{"another tag", tag("v2.0.0"), tag("v1.0.0"), false},
		{
			"another release",
			&model.Pipeline{Event: model.EventRelease, Ref: "refs/tags/v2.0.0"},
			&model.Pipeline{Event: model.EventRelease, Ref: "refs/tags/v1.0.0"},
			false,
		},
		{"a deployment to the same target", deploy("production", ""), deploy("production", ""), true},
		{"a deployment to another target", deploy("production", ""), deploy("staging", ""), false},
		{"another task on the same target", deploy("production", "migrate"), deploy("production", "deploy"), false},
		{"the same pull request", pull("refs/pull/7/head", "feature:main"), pull("refs/pull/7/head", "feature:main"), true},
		{"another pull request with the same branch names", pull("refs/pull/8/head", "patch-1:main"), pull("refs/pull/7/head", "patch-1:main"), false},
		{
			// Bitbucket Data Center stores the source branch in the ref.
			"a pull request from the same branch into another base branch",
			pull("refs/heads/feature", "feature:release"),
			pull("refs/heads/feature", "feature:main"),
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, sameContext(tt.starting, tt.active))
		})
	}
}
