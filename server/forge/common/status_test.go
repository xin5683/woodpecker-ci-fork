// Copyright 2022 Woodpecker Authors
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

package common

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/model"
)

func TestStatusError(t *testing.T) {
	t.Parallel()

	answer := errors.New("the answer of the forge")
	for code, refused := range map[int]bool{
		http.StatusForbidden: true,
		http.StatusNotFound:  true,
		// An expired token, a state the status already has and a forge that
		// is down say nothing about the user's access to the repository.
		http.StatusUnauthorized: false,
		http.StatusBadRequest:   false,
		http.StatusBadGateway:   false,
		0:                       false,
	} {
		err := StatusError(code, answer)
		assert.ErrorIs(t, err, answer, "HTTP %d", code)
		assert.Equal(t, refused, errors.Is(err, &types.ErrStatusRefused{}), "HTTP %d", code)
	}

	assert.NoError(t, StatusError(http.StatusForbidden, nil))
}

func TestGetPipelineStatusContext(t *testing.T) {
	origFormat := server.Config.Server.StatusContextFormat
	origCtx := server.Config.Server.StatusContext
	defer func() {
		server.Config.Server.StatusContextFormat = origFormat
		server.Config.Server.StatusContext = origCtx
	}()

	repo := &model.Repo{Owner: "user1", Name: "repo1"}
	pipeline := &model.Pipeline{Event: model.EventPull}
	workflow := &model.Workflow{Name: "lint"}

	assert.EqualValues(t, "", GetPipelineStatusContext(repo, pipeline, workflow))

	server.Config.Server.StatusContext = "ci/crow"
	server.Config.Server.StatusContextFormat = "{{ .context }}/{{ .event }}/{{ .workflow }}"
	for _, event := range []model.WebhookEvent{
		model.EventPull,
		model.EventPullClosed,
		model.EventPullMerged,
		model.EventPullEdited,
	} {
		pipeline.Event = event
		assert.EqualValues(t, "ci/crow/pr/lint", GetPipelineStatusContext(repo, pipeline, workflow))
	}
	pipeline.Event = model.EventPush
	assert.EqualValues(t, "ci/crow/push/lint", GetPipelineStatusContext(repo, pipeline, workflow))

	server.Config.Server.StatusContext = "ci"
	server.Config.Server.StatusContextFormat = "{{ .context }}:{{ .owner }}/{{ .repo }}:{{ .event }}:{{ .workflow }}"
	assert.EqualValues(t, "ci:user1/repo1:push:lint", GetPipelineStatusContext(repo, pipeline, workflow))
}

func TestGetPipelineStatusURL(t *testing.T) {
	origHost := server.Config.Server.Host
	defer func() { server.Config.Server.Host = origHost }()
	server.Config.Server.Host = "https://ci.example.com"

	repo := &model.Repo{ID: 7}
	pipeline := &model.Pipeline{Number: 3}
	workflow := &model.Workflow{PID: 2}

	assert.Equal(t, "https://ci.example.com/repos/7/pipeline/3/2", GetPipelineStatusURL(repo, pipeline, workflow))
	assert.Equal(t, "https://ci.example.com/repos/7/pipeline/3", GetPipelineStatusURL(repo, pipeline, nil))

	// A status without a stored pipeline links to the repository.
	assert.Equal(t, "https://ci.example.com/repos/7", GetPipelineStatusURL(repo, &model.Pipeline{}, workflow))
}

func TestGetPipelineStatusURLAppLink(t *testing.T) {
	origHost, origBase := server.Config.Server.Host, server.Config.Server.AppLinkBase
	defer func() { server.Config.Server.Host, server.Config.Server.AppLinkBase = origHost, origBase }()
	server.Config.Server.Host = "https://ci.example.com"
	server.Config.Server.AppLinkBase = "https://crowci.com/o/"

	got := GetPipelineStatusURL(&model.Repo{ID: 7}, &model.Pipeline{Number: 3}, &model.Workflow{PID: 2})
	assert.Equal(t, "https://crowci.com/o/#u=https%3A%2F%2Fci.example.com%2Frepos%2F7%2Fpipeline%2F3%2F2", got)
}

func TestGetWorkflowStatusDescription(t *testing.T) {
	t.Parallel()

	workflow := &model.Workflow{State: model.StatusSuccess}
	assert.Equal(t, "Pipeline was successful", GetWorkflowStatusDescription(&model.Pipeline{Number: 3}, workflow))
	assert.Equal(t, "No workflow applies to this pull request", GetWorkflowStatusDescription(&model.Pipeline{}, workflow))
}
