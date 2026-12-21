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
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/errors/types"
	"codefloe.com/crowci/crow/v7/server"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	forge_types "codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

// What a forge client returns when the forge answers 403 or 404 to a status.
var errStatusRefused = &forge_types.ErrStatusRefused{Err: errors.New("user should have a permission to write to a repo")}

func TestSetCommitStatus(t *testing.T) {
	t.Parallel()

	repo := &model.Repo{ID: 1, UserID: 7, ForgeID: 2, FullName: "other/widgets"}
	repoUser := &model.User{ID: 7, Login: "alice"}
	workflow := &model.Workflow{ID: 3, Name: "test"}
	lintWarning := &types.PipelineError{Type: types.PipelineErrorTypeLinter, Message: "some lint warning", IsWarning: true}

	t.Run("a status the forge takes leaves the pipeline alone", func(t *testing.T) {
		t.Parallel()
		_forge := forge_mocks.NewMockForge(t)
		_store := store_mocks.NewMockStore(t)
		pipeline := &model.Pipeline{ID: 5, Number: 2}
		_forge.On("Status", mock.Anything, repoUser, repo, pipeline, workflow).Return(nil)

		require.NoError(t, SetCommitStatus(t.Context(), _forge, _store, repoUser, repo, pipeline, workflow))

		assert.Empty(t, pipeline.Errors)
	})

	t.Run("a status that fails for another reason than a refusal is no warning", func(t *testing.T) {
		t.Parallel()
		// GitLab answers this to a state the status already has, on every pipeline.
		notRefused := errors.New("400 Cannot transition status via :enqueue from :pending")
		_forge := forge_mocks.NewMockForge(t)
		_store := store_mocks.NewMockStore(t)
		pipeline := &model.Pipeline{ID: 5, Number: 2}
		_forge.On("Status", mock.Anything, repoUser, repo, pipeline, workflow).Return(notRefused)

		require.ErrorIs(t, SetCommitStatus(t.Context(), _forge, _store, repoUser, repo, pipeline, workflow), notRefused)

		assert.Empty(t, pipeline.Errors)
	})

	t.Run("a refused status of the repository's user says how to take the repository over", func(t *testing.T) {
		t.Parallel()
		_forge := forge_mocks.NewMockForge(t)
		_store := store_mocks.NewMockStore(t)
		pipeline := &model.Pipeline{ID: 5, Number: 2, Errors: []*types.PipelineError{lintWarning}}
		_forge.On("Status", mock.Anything, repoUser, repo, pipeline, workflow).Return(errStatusRefused)
		_store.On("UserForgeGet", repoUser.ID, repo.ForgeID).Return(nil, errors.New("no such row"))
		_store.On("UpdatePipelineErrors", pipeline).Return(nil).Once()

		require.ErrorIs(t, SetCommitStatus(t.Context(), _forge, _store, repoUser, repo, pipeline, workflow), errStatusRefused)

		require.Len(t, pipeline.Errors, 2)
		assert.Same(t, lintWarning, pipeline.Errors[0], "the warnings the pipeline has stay")
		warning := pipeline.Errors[1]
		assert.Equal(t, types.PipelineErrorTypeGeneric, warning.Type)
		assert.True(t, warning.IsWarning)
		assert.Contains(t, warning.Message, "forge token of `alice`")
		assert.Contains(t, warning.Message, "`crow repo chown other/widgets`")
		assert.NotContains(t, warning.Message, errStatusRefused.Err.Error())
	})

	t.Run("the warning names the user's account on the forge of the repository", func(t *testing.T) {
		t.Parallel()
		_forge := forge_mocks.NewMockForge(t)
		_store := store_mocks.NewMockStore(t)
		pipeline := &model.Pipeline{ID: 5, Number: 2}
		_forge.On("Status", mock.Anything, repoUser, repo, pipeline, workflow).Return(errStatusRefused)
		_store.On("UserForgeGet", repoUser.ID, repo.ForgeID).Return(&model.UserForge{ForgeLogin: "alice-work"}, nil)
		_store.On("UpdatePipelineErrors", pipeline).Return(nil).Once()

		require.Error(t, SetCommitStatus(t.Context(), _forge, _store, repoUser, repo, pipeline, workflow))

		require.Len(t, pipeline.Errors, 1)
		assert.Contains(t, pipeline.Errors[0].Message, "forge token of `alice-work`")
		assert.NotContains(t, pipeline.Errors[0].Message, "`alice`")
	})

	t.Run("a refused status of somebody else does not send the admin to chown", func(t *testing.T) {
		t.Parallel()
		_forge := forge_mocks.NewMockForge(t)
		_store := store_mocks.NewMockStore(t)
		pipeline := &model.Pipeline{ID: 5, Number: 2}
		approver := &model.User{ID: 9, Login: "bob"}
		_forge.On("Status", mock.Anything, approver, repo, pipeline, workflow).Return(errStatusRefused)
		_store.On("UserForgeGet", approver.ID, repo.ForgeID).Return(&model.UserForge{ForgeLogin: "bob"}, nil)
		_store.On("UpdatePipelineErrors", pipeline).Return(nil).Once()

		require.Error(t, SetCommitStatus(t.Context(), _forge, _store, approver, repo, pipeline, workflow))

		require.Len(t, pipeline.Errors, 1)
		assert.True(t, pipeline.Errors[0].IsWarning)
		assert.Contains(t, pipeline.Errors[0].Message, "forge token of `bob`, and the forge does not let `bob` write to `other/widgets`")
		assert.NotContains(t, pipeline.Errors[0].Message, "chown")
	})

	t.Run("a warning that cannot be saved still reaches the caller's pipeline", func(t *testing.T) {
		t.Parallel()
		_forge := forge_mocks.NewMockForge(t)
		_store := store_mocks.NewMockStore(t)
		pipeline := &model.Pipeline{ID: 5, Number: 2}
		_forge.On("Status", mock.Anything, repoUser, repo, pipeline, workflow).Return(errStatusRefused)
		_store.On("UserForgeGet", repoUser.ID, repo.ForgeID).Return(nil, errors.New("database is gone"))
		_store.On("UpdatePipelineErrors", pipeline).Return(errors.New("database is gone")).Once()

		require.ErrorIs(t, SetCommitStatus(t.Context(), _forge, _store, repoUser, repo, pipeline, workflow), errStatusRefused)

		assert.Len(t, pipeline.Errors, 1)
	})
}

// A pipeline sends a status for each workflow at each change of state. All of
// them are refused for the same reason, so they share one warning.
func TestUpdatePipelineStatusWarnsOnce(t *testing.T) {
	t.Parallel()

	repo := &model.Repo{ID: 1, UserID: 7, FullName: "other/widgets"}
	repoUser := &model.User{ID: 7, Login: "alice"}
	pipeline := &model.Pipeline{ID: 5, Number: 2, Workflows: []*model.Workflow{
		{ID: 3, Name: "lint"},
		{ID: 4, Name: "test"},
	}}

	_forge := forge_mocks.NewMockForge(t)
	_store := store_mocks.NewMockStore(t)
	_forge.On("Status", mock.Anything, repoUser, repo, pipeline, mock.Anything).Return(errStatusRefused)
	_store.On("UserForgeGet", repoUser.ID, repo.ForgeID).Return(&model.UserForge{ForgeLogin: "alice"}, nil)
	_store.On("UpdatePipelineErrors", pipeline).Return(nil).Once()

	updatePipelineStatus(t.Context(), _forge, _store, pipeline, repo, repoUser)
	updatePipelineStatus(t.Context(), _forge, _store, pipeline, repo, repoUser)

	assert.Len(t, pipeline.Errors, 1)
	// The first refusal ends a round, as it did before the warning existed.
	_forge.AssertNumberOfCalls(t, "Status", 2)
}

// recordingPublisher keeps the events in the order they were published.
type recordingPublisher struct {
	t      *testing.T
	events []model.Event
}

func (p *recordingPublisher) Publish(message pubsub.Message) {
	var event model.Event
	require.NoError(p.t, json.Unmarshal(message.Data, &event))
	p.events = append(p.events, event)
}

func (*recordingPublisher) Subscribe(context.Context, pubsub.Receiver) {}

// The event of a pipeline leaves before its statuses are sent. A page that is
// open on the pipeline gets a second event once a status was refused, so it
// shows the warning without a reload.
func TestPublishPipelineSendsTheWarning(t *testing.T) {
	repo := &model.Repo{ID: 1, UserID: 7, FullName: "other/widgets"}
	repoUser := &model.User{ID: 7, Login: "alice"}

	publish := func(t *testing.T, statusErr error) []model.Event {
		t.Helper()
		publisher := &recordingPublisher{t: t}
		originalPubsub := server.Config.Services.Pubsub
		server.Config.Services.Pubsub = publisher
		defer func() { server.Config.Services.Pubsub = originalPubsub }()

		pipeline := &model.Pipeline{ID: 5, Number: 2, Workflows: []*model.Workflow{{ID: 3, Name: "test"}}}
		_forge := forge_mocks.NewMockForge(t)
		_store := store_mocks.NewMockStore(t)
		_forge.On("Status", mock.Anything, repoUser, repo, pipeline, mock.Anything).Return(statusErr)
		if statusErr != nil {
			_store.On("UserForgeGet", repoUser.ID, repo.ForgeID).Return(&model.UserForge{ForgeLogin: "alice"}, nil)
			_store.On("UpdatePipelineErrors", pipeline).Return(nil).Once()
		}

		publishPipeline(t.Context(), _forge, _store, pipeline, repo, repoUser)
		return publisher.events
	}

	t.Run("a status the forge takes needs one event", func(t *testing.T) {
		got := publish(t, nil)
		require.Len(t, got, 1)
		assert.Empty(t, got[0].Pipeline.Errors)
	})

	t.Run("a refused status follows in a second event", func(t *testing.T) {
		got := publish(t, errStatusRefused)
		require.Len(t, got, 2)
		assert.Empty(t, got[0].Pipeline.Errors)
		require.Len(t, got[1].Pipeline.Errors, 1)
		assert.True(t, got[1].Pipeline.Errors[0].IsWarning)
	})
}
