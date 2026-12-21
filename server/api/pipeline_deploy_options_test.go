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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	forge_types "codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/model"
)

const deployConfigBuild = `
when:
  event: push
steps:
  - name: build
    image: alpine
`

const deployConfigDeploy = `
when:
  event: deployment
  environment: [staging, production, "preview-*"]
variables:
  version:
    required: true
    pattern: 'v[0-9]+'
  region:
    options: [eu, us]
steps:
  - name: migrate
    image: alpine
    when:
      task: migrate
  - name: smoke
    image: alpine
    when:
      environment: staging
      task: [smoke, "nightly-*"]
`

const deployConfigProdOnly = `
when:
  - event: deployment
    environment: production
    task: rollback
approval:
  required: true
  approvers:
    users: [alice]
    teams: [acme/ops]
  timeout: 2h
steps:
  - name: rollback
    image: alpine
`

func deployConfigs(t *testing.T, data ...string) []*model.Config {
	t.Helper()
	configs := make([]*model.Config, 0, len(data))
	for i, d := range data {
		configs = append(configs, &model.Config{ID: int64(i + 1), Name: []string{".crow/build.yaml", ".crow/deploy.yaml", ".crow/rollback.yaml"}[i], Data: []byte(d)})
	}
	return configs
}

func workflowNames(wfs []DeployWorkflow) []string {
	names := make([]string, 0, len(wfs))
	for _, wf := range wfs {
		names = append(names, wf.Name)
	}
	return names
}

func TestDeployOptions(t *testing.T) {
	repo := &model.Repo{ID: 1, UserID: 2, Owner: "acme", Name: "app", FullName: "acme/app"}
	pl := &model.Pipeline{ID: 9, Number: 1, Event: model.EventPush, Branch: "main", Status: model.StatusSuccess}

	tests := []struct {
		name          string
		environment   string
		task          string
		wantTasks     []string
		wantWorkflows []string
	}{
		{name: "all", wantTasks: []string{"migrate", "rollback", "smoke"}, wantWorkflows: []string{"deploy", "rollback"}},
		{name: "staging", environment: "staging", wantTasks: []string{"migrate", "smoke"}, wantWorkflows: []string{"deploy"}},
		{name: "production", environment: "production", wantTasks: []string{"migrate", "rollback"}, wantWorkflows: []string{"deploy"}},
		{name: "production rollback", environment: "production", task: "rollback", wantTasks: []string{"migrate", "rollback"}, wantWorkflows: []string{"deploy", "rollback"}},
		{name: "pattern", environment: "preview-42", wantTasks: []string{"migrate"}, wantWorkflows: []string{"deploy"}},
		{name: "unknown", environment: "qa", wantTasks: []string{}, wantWorkflows: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, st := deployTestCtx(t, repo, pl, "")
			st.On("ConfigsForPipeline", pl.ID).Return(deployConfigs(t, deployConfigBuild, deployConfigDeploy, deployConfigProdOnly), nil)

			out, err := GetPipelineDeployOptions(testCtx(c), &GetPipelineDeployOptionsInput{Number: 1, Environment: tt.environment, Task: tt.task})
			require.NoError(t, err)

			assert.Equal(t, []string{"production", "staging"}, out.Body.Environments)
			assert.Equal(t, []string{"preview-*"}, out.Body.EnvironmentPatterns)
			assert.False(t, out.Body.AnyEnvironment)
			assert.Equal(t, tt.wantTasks, out.Body.Tasks)
			assert.Equal(t, tt.wantWorkflows, workflowNames(out.Body.Workflows))
		})
	}
}

func TestDeployOptionsApproval(t *testing.T) {
	repo := &model.Repo{ID: 1, UserID: 2, Owner: "acme", Name: "app", FullName: "acme/app"}
	pl := &model.Pipeline{ID: 9, Number: 1, Event: model.EventPush, Branch: "main", Status: model.StatusSuccess}
	c, st := deployTestCtx(t, repo, pl, "")
	st.On("ConfigsForPipeline", pl.ID).Return(deployConfigs(t, deployConfigBuild, deployConfigDeploy, deployConfigProdOnly), nil)

	out, err := GetPipelineDeployOptions(testCtx(c), &GetPipelineDeployOptionsInput{Number: 1, Environment: "production", Task: "rollback"})
	require.NoError(t, err)
	require.Len(t, out.Body.Workflows, 2)
	assert.Nil(t, out.Body.Workflows[0].Approval)
	assert.Equal(t, &DeployApproval{Users: []string{"alice"}, Teams: []string{"acme/ops"}, Timeout: "2h"}, out.Body.Workflows[1].Approval)
}

func TestDeployOptionsAnyEnvironment(t *testing.T) {
	repo := &model.Repo{ID: 1, UserID: 2, FullName: "acme/app"}
	pl := &model.Pipeline{ID: 9, Number: 1, Event: model.EventPush, Status: model.StatusSuccess}
	c, st := deployTestCtx(t, repo, pl, "")
	st.On("ConfigsForPipeline", pl.ID).Return(deployConfigs(t, "steps:\n  - name: a\n    image: alpine\n"), nil)

	out, err := GetPipelineDeployOptions(testCtx(c), &GetPipelineDeployOptionsInput{Number: 1, Environment: "anything"})
	require.NoError(t, err)
	assert.True(t, out.Body.AnyEnvironment)
	assert.Empty(t, out.Body.Environments)
	assert.Equal(t, []string{"build"}, workflowNames(out.Body.Workflows))
}

func TestPostPipelineDeployValidation(t *testing.T) {
	tests := []struct {
		name    string
		configs []string
		input   PostPipelineInput
		query   string
		want    int
	}{
		{
			name:    "unknown target",
			configs: []string{deployConfigBuild, deployConfigDeploy},
			input:   PostPipelineInput{Number: 1, Event: "deployment", DeployTo: "qa"},
			query:   "event=deployment&deploy_to=qa&version=v1",
			want:    http.StatusBadRequest,
		},
		{
			name:    "missing required variable",
			configs: []string{deployConfigBuild, deployConfigDeploy},
			input:   PostPipelineInput{Number: 1, Event: "deployment", DeployTo: "staging"},
			query:   "event=deployment&deploy_to=staging",
			want:    http.StatusBadRequest,
		},
		{
			name:    "variable outside its options",
			configs: []string{deployConfigBuild, deployConfigDeploy},
			input:   PostPipelineInput{Number: 1, Event: "deployment", DeployTo: "staging"},
			query:   "event=deployment&deploy_to=staging&version=v1&region=asia",
			want:    http.StatusBadRequest,
		},
		{
			name:    "variable not matching its pattern",
			configs: []string{deployConfigBuild, deployConfigDeploy},
			input:   PostPipelineInput{Number: 1, Event: "deployment", DeployTo: "preview-1"},
			query:   "event=deployment&deploy_to=preview-1&version=latest",
			want:    http.StatusBadRequest,
		},
		{
			name:    "task no workflow runs for",
			configs: []string{deployConfigBuild, deployConfigProdOnly},
			input:   PostPipelineInput{Number: 1, Event: "deployment", DeployTo: "production", DeployTask: "migrate"},
			query:   "event=deployment&deploy_to=production&deploy_task=migrate",
			want:    http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &model.Repo{ID: 1, UserID: 2, FullName: "acme/app", AllowDeploy: true}
			pl := &model.Pipeline{ID: 9, Number: 1, Event: model.EventPush, Branch: "main", Status: model.StatusSuccess}
			c, st := deployTestCtx(t, repo, pl, tt.query)
			st.On("ConfigsForPipeline", pl.ID).Return(deployConfigs(t, tt.configs...), nil)

			_, err := PostPipeline(testCtx(c), &tt.input)

			assertStatus(t, err, tt.want)
			st.AssertNotCalled(t, "CreatePipeline", mock.Anything)
		})
	}
}

func TestValidateDeployAccepts(t *testing.T) {
	repo := &model.Repo{ID: 1, FullName: "acme/app"}
	pl := &model.Pipeline{ID: 9, Number: 1, Event: model.EventPush, Branch: "main"}
	parse := func(data ...string) []*deployWorkflow {
		files := make([]*forge_types.FileMeta, 0, len(data))
		for _, cfg := range deployConfigs(t, data...) {
			files = append(files, &forge_types.FileMeta{Name: cfg.Name, Data: cfg.Data})
		}
		return parseDeployWorkflows(files)
	}

	t.Run("declared variables satisfied, undeclared allowed", func(t *testing.T) {
		err := validateDeploy(parse(deployConfigBuild, deployConfigDeploy), repo, pl, "preview-7", "", map[string]string{"version": "v2", "region": "eu", "EXTRA": "x"})
		assert.NoError(t, err)
	})
	t.Run("configs without deployments are left to the filters", func(t *testing.T) {
		err := validateDeploy(parse(deployConfigBuild), repo, pl, "anything", "", nil)
		assert.NoError(t, err)
	})
}
