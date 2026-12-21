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
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"codefloe.com/crowci/crow/v7/server"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	forge_types "codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/model"
	config_mocks "codefloe.com/crowci/crow/v7/server/services/config/mocks"
	manager_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	registry_mocks "codefloe.com/crowci/crow/v7/server/services/registry/mocks"
	secret_mocks "codefloe.com/crowci/crow/v7/server/services/secret/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

// A config whose only workflow never runs for a pull request.
var pushOnlyConfig = []*forge_types.FileMeta{{
	Name: ".crow/test.yaml",
	Data: []byte("when:\n  event: push\nsteps:\n  test:\n    image: alpine\n    commands: [echo hi]\n"),
}}

// TestCreateReportsSkippedPull drives Create through each way a pull request
// can end up without a pipeline and checks which of them report the skipped
// status. It replaces the global services manager and must not run in parallel.
func TestCreateReportsSkippedPull(t *testing.T) {
	for _, tc := range []struct {
		name        string
		message     string
		configs     []*forge_types.FileMeta
		configErr   error
		approval    model.ApprovalMode
		fromFork    bool
		wantsStatus bool
	}{
		{name: "all workflows filtered", configs: pushOnlyConfig, wantsStatus: true},
		{name: "no config", configErr: &forge_types.ErrConfigNotFound{Configs: []string{".crow"}}, wantsStatus: true},
		{name: "filtered fork pull request waiting for approval", configs: pushOnlyConfig, approval: model.RequireApprovalForks, fromFork: true},
		{name: "fork pull request without config waiting for approval", configErr: &forge_types.ErrConfigNotFound{}, approval: model.RequireApprovalForks, fromFork: true},
		{name: "skip ci", message: "docs [skip ci]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := &model.User{ID: 1, Login: "owner"}
			approval := tc.approval
			if approval == "" {
				approval = model.RequireApprovalNone
			}
			repo := &model.Repo{ID: 7, UserID: user.ID, ForgeID: 1, FullName: "acme/app", SkippedPRStatus: true, RequireApproval: approval}
			pipeline := &model.Pipeline{Event: model.EventPull, Commit: "abc", Ref: "refs/pull/1/head", Message: tc.message, FromFork: tc.fromFork}

			_store := store_mocks.NewMockStore(t)
			_store.On("GetUser", user.ID).Return(user, nil)
			_store.On("UserForgeGet", user.ID, repo.ForgeID).Return(nil, sql.ErrNoRows)
			_store.On("ApprovedPullRequestFind", mock.Anything, mock.Anything).Return(nil, sql.ErrNoRows).Maybe()
			_store.On("CreatePipeline", mock.Anything).Run(func(args mock.Arguments) {
				if p, ok := args.Get(0).(*model.Pipeline); ok {
					p.Number = 4
				}
			}).Return(nil).Maybe()
			_store.On("DeletePipeline", mock.Anything).Return(nil).Maybe()
			_store.On("ConfigPersist", mock.Anything).Return(&model.Config{ID: 1}, nil).Maybe()
			_store.On("PipelineConfigCreate", mock.Anything).Return(nil).Maybe()
			_store.On("ConfigsForPipeline", mock.Anything).Return(nil, nil).Maybe()
			_store.On("GetPipelineLastBefore", mock.Anything, mock.Anything, mock.Anything).Return(nil, sql.ErrNoRows).Maybe()

			_forge := forge_mocks.NewMockForge(t)
			_forge.On("Netrc", mock.Anything, mock.Anything).Return(&model.Netrc{}, nil).Maybe()
			_forge.On("Name").Return("forgejo").Maybe()
			_forge.On("URL").Return("https://forge.example.com").Maybe()
			if tc.wantsStatus {
				_forge.On("Status", mock.Anything, user, repo,
					mock.MatchedBy(func(p *model.Pipeline) bool { return p.Number == 0 && p.Commit == "abc" }),
					mock.MatchedBy(func(w *model.Workflow) bool {
						return w.Name == SkippedWorkflowName && w.State == model.StatusSuccess
					}),
				).Return(nil).Once()
			}

			configService := config_mocks.NewMockService(t)
			configService.On("Fetch", mock.Anything, _forge, user, repo, mock.Anything, mock.Anything, false).Return(tc.configs, tc.configErr).Maybe()
			secretService := secret_mocks.NewMockService(t)
			secretService.On("SecretListPipeline", repo, mock.Anything).Return(nil, nil).Maybe()
			registryService := registry_mocks.NewMockService(t)
			registryService.On("RegistryListPipeline", repo, mock.Anything).Return(nil, nil).Maybe()

			manager := manager_mocks.NewMockManager(t)
			manager.On("ForgeFromRepo", repo).Return(_forge, nil).Maybe()
			manager.On("ConfigServiceFromRepo", repo).Return(configService).Maybe()
			manager.On("SecretServiceFromRepo", repo).Return(secretService).Maybe()
			manager.On("RegistryServiceFromRepo", repo).Return(registryService).Maybe()
			manager.On("EnvironmentService").Return(nil).Maybe()

			oldManager := server.Config.Services.Manager
			server.Config.Services.Manager = manager
			t.Cleanup(func() { server.Config.Services.Manager = oldManager })

			_, err := Create(t.Context(), _store, repo, pipeline)
			assert.True(t, errors.Is(err, ErrFiltered), "got %v", err)
			// The mocks fail the test on a status they did not expect.
		})
	}
}
