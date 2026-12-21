// Copyright 2026 Crow Authors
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

	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
)

func TestReportSkippedPull(t *testing.T) {
	t.Parallel()

	user := &model.User{Login: "owner"}

	t.Run("reports success for a pull request", func(t *testing.T) {
		t.Parallel()
		repo := &model.Repo{SkippedPRStatus: true}
		pipeline := &model.Pipeline{Number: 5, Event: model.EventPull, Status: model.StatusCreated, Commit: "abc"}

		_forge := forge_mocks.NewMockForge(t)
		_forge.On("Status", mock.Anything, user, repo,
			mock.MatchedBy(func(p *model.Pipeline) bool { return p.Number == 0 && p.Commit == "abc" && p.Event == model.EventPull }),
			mock.MatchedBy(func(w *model.Workflow) bool {
				return w.Name == SkippedWorkflowName && w.State == model.StatusSuccess
			}),
		).Return(nil).Once()

		reportSkippedPull(t.Context(), _forge, user, repo, pipeline)

		// The caller's pipeline keeps its number.
		assert.EqualValues(t, 5, pipeline.Number)
	})

	t.Run("logs a forge error only", func(t *testing.T) {
		t.Parallel()
		repo := &model.Repo{SkippedPRStatus: true}
		pipeline := &model.Pipeline{Event: model.EventPull, Status: model.StatusCreated}

		_forge := forge_mocks.NewMockForge(t)
		_forge.On("Status", mock.Anything, user, repo, mock.Anything, mock.Anything).Return(errors.New("forge is down")).Once()

		reportSkippedPull(t.Context(), _forge, user, repo, pipeline)
	})

	for name, tc := range map[string]struct {
		repo     *model.Repo
		pipeline *model.Pipeline
	}{
		"setting disabled": {
			repo:     &model.Repo{},
			pipeline: &model.Pipeline{Event: model.EventPull, Status: model.StatusCreated},
		},
		"push event": {
			repo:     &model.Repo{SkippedPRStatus: true},
			pipeline: &model.Pipeline{Event: model.EventPush, Status: model.StatusCreated},
		},
		"edited pull request": {
			repo:     &model.Repo{SkippedPRStatus: true},
			pipeline: &model.Pipeline{Event: model.EventPullEdited, Status: model.StatusCreated},
		},
		"pull request waiting for approval": {
			repo:     &model.Repo{SkippedPRStatus: true},
			pipeline: &model.Pipeline{Event: model.EventPull, Status: model.StatusBlocked},
		},
	} {
		t.Run("skips: "+name, func(t *testing.T) {
			t.Parallel()
			// The mock fails the test on any call.
			_forge := forge_mocks.NewMockForge(t)
			reportSkippedPull(t.Context(), _forge, user, tc.repo, tc.pipeline)
		})
	}
}
