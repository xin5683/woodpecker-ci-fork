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

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	mocks_manager "codefloe.com/crowci/crow/v7/server/services/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// deployTestCtx builds a request context for repo with a mocked store and
// forge manager. The returned store is set up for the lookups every handler
// makes before it reaches the deploy rules.
func deployTestCtx(t *testing.T, repo *model.Repo, pl *model.Pipeline, query string) (*gin.Context, *store_mocks.MockStore) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	st := new(store_mocks.MockStore)
	fmgr := new(mocks_manager.MockManager)
	frg := new(forge_mocks.MockForge)
	original := server.Config.Services.Manager
	server.Config.Services.Manager = fmgr
	t.Cleanup(func() { server.Config.Services.Manager = original })

	owner := &model.User{ID: repo.UserID}
	st.On("GetUser", repo.UserID).Return(owner, nil)
	st.On("UserForgeGet", mock.Anything, repo.ForgeID).Return(nil, types.RecordNotExist)
	st.On("GetPipelineNumber", repo, pl.Number).Return(pl, nil)
	fmgr.On("ForgeByID", repo.ForgeID).Return(frg, nil)
	fmgr.On("ForgeFromRepo", repo).Return(frg, nil)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("store", st)
	c.Set("repo", repo)
	c.Set("user", &model.User{ID: 7, Login: "dev"})
	var err error
	c.Request, err = http.NewRequest(http.MethodPost, "/?"+query, nil)
	require.NoError(t, err)
	return c, st
}

func assertStatus(t *testing.T, err error, want int) {
	t.Helper()
	var humaErr huma.StatusError
	require.ErrorAs(t, err, &humaErr)
	assert.Equal(t, want, humaErr.GetStatus(), humaErr.Error())
}

func TestPostPipelineDeployRules(t *testing.T) {
	tests := []struct {
		name        string
		allowDeploy bool
		pipeline    model.Pipeline
		input       PostPipelineInput
		query       string
		want        int
	}{
		{
			name:     "deployments disabled",
			pipeline: model.Pipeline{Number: 1, Event: model.EventPush, Status: model.StatusSuccess},
			input:    PostPipelineInput{Number: 1, Event: "deployment", DeployTo: "prod"},
			query:    "event=deployment&deploy_to=prod",
			want:     http.StatusForbidden,
		},
		{
			name:     "permission is checked before pipeline status",
			pipeline: model.Pipeline{Number: 1, Event: model.EventPush, Status: model.StatusFailure},
			input:    PostPipelineInput{Number: 1, Event: "deployment", DeployTo: "prod"},
			query:    "event=deployment&deploy_to=prod",
			want:     http.StatusForbidden,
		},
		{
			name:     "restarting a deployment when deployments are disabled",
			pipeline: model.Pipeline{Number: 1, Event: model.EventDeploy, DeployTo: "prod", Status: model.StatusSuccess},
			input:    PostPipelineInput{Number: 1},
			want:     http.StatusForbidden,
		},
		{
			name:        "new deployment from a failed pipeline",
			allowDeploy: true,
			pipeline:    model.Pipeline{Number: 1, Event: model.EventPush, Status: model.StatusFailure},
			input:       PostPipelineInput{Number: 1, Event: "deployment", DeployTo: "prod"},
			query:       "event=deployment&deploy_to=prod",
			want:        http.StatusConflict,
		},
		{
			name:        "new deployment without a target",
			allowDeploy: true,
			pipeline:    model.Pipeline{Number: 1, Event: model.EventPush, Status: model.StatusSuccess},
			input:       PostPipelineInput{Number: 1, Event: "deployment"},
			query:       "event=deployment",
			want:        http.StatusBadRequest,
		},
		{
			name:        "failed deployment sent to another target",
			allowDeploy: true,
			pipeline:    model.Pipeline{Number: 1, Event: model.EventDeploy, DeployTo: "staging", Status: model.StatusFailure},
			input:       PostPipelineInput{Number: 1, Event: "deployment", DeployTo: "prod"},
			query:       "event=deployment&deploy_to=prod",
			want:        http.StatusConflict,
		},
		{
			name:        "other event overrides are rejected",
			allowDeploy: true,
			pipeline:    model.Pipeline{Number: 1, Event: model.EventPush, Status: model.StatusSuccess},
			input:       PostPipelineInput{Number: 1, Event: "push"},
			query:       "event=push",
			want:        http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &model.Repo{ID: 1, UserID: 2, FullName: "acme/app", AllowDeploy: tt.allowDeploy}
			pl := tt.pipeline
			c, st := deployTestCtx(t, repo, &pl, tt.query)

			_, err := PostPipeline(testCtx(c), &tt.input)

			assertStatus(t, err, tt.want)
			st.AssertNotCalled(t, "CreatePipeline", mock.Anything)
		})
	}
}

func TestRerunDeploymentChecksDeployRules(t *testing.T) {
	repo := &model.Repo{ID: 1, UserID: 2, FullName: "acme/app", AllowDeploy: false}
	pl := &model.Pipeline{Number: 1, Event: model.EventDeploy, DeployTo: "prod", Status: model.StatusFailure}

	t.Run("workflow", func(t *testing.T) {
		c, _ := deployTestCtx(t, repo, pl, "")
		_, err := RerunWorkflow(testCtx(c), &RerunWorkflowInput{Number: 1, WorkflowID: 3})
		assertStatus(t, err, http.StatusForbidden)
	})

	t.Run("step", func(t *testing.T) {
		c, _ := deployTestCtx(t, repo, pl, "")
		_, err := RerunStep(testCtx(c), &RerunStepInput{Number: 1, WorkflowID: 3, StepID: 4})
		assertStatus(t, err, http.StatusForbidden)
	})
}
