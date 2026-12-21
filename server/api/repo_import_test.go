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
	"context"
	"errors"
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
	mocks_services "codefloe.com/crowci/crow/v7/server/services/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
)

const (
	importSourceForgeID int64 = 1
	importTargetForgeID int64 = 2
	importTestOwner           = "acme"
)

type importFixture struct {
	store  store.Store
	user   *model.User
	source *model.Repo
	forge  *forge_mocks.MockForge
}

func newImportFixture(t *testing.T) *importFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)

	s, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	require.NoError(t, s.Migrate(context.Background(), false))
	t.Cleanup(func() { _ = s.Close() })

	user := &model.User{Login: "alice", ForgeID: importSourceForgeID, ForgeRemoteID: "1", Hash: "alice"}
	require.NoError(t, s.CreateUser(user))
	require.NoError(t, s.UserForgeCreate(&model.UserForge{
		UserID: user.ID, ForgeID: importTargetForgeID, ForgeLogin: "alice", ForgeRemoteID: "1",
	}))

	sourceOrg := &model.Org{Name: importTestOwner, ForgeID: importSourceForgeID}
	require.NoError(t, s.OrgCreate(sourceOrg))
	require.NoError(t, s.SecretCreate(&model.Secret{
		OrgID: sourceOrg.ID, Name: "org_token", Value: "value", Events: []model.WebhookEvent{model.EventPush},
	}))

	source := newImportRepo(t, s, user, "app", true)
	require.NoError(t, s.SecretCreate(&model.Secret{
		RepoID: source.ID, Name: "repo_token", Value: "value", Events: []model.WebhookEvent{model.EventPush},
	}))

	forge := forge_mocks.NewMockForge(t)
	manager := mocks_services.NewMockManager(t)
	manager.On("ForgeByID", mock.Anything).Return(forge, nil).Maybe()
	forge.On("URL").Return("https://old.example.com").Maybe()
	oldManager := server.Config.Services.Manager
	server.Config.Services.Manager = manager
	t.Cleanup(func() { server.Config.Services.Manager = oldManager })

	return &importFixture{store: s, user: user, source: source, forge: forge}
}

func newImportRepo(t *testing.T, s store.Store, user *model.User, name string, admin bool) *model.Repo {
	t.Helper()
	repo := &model.Repo{
		ForgeID:       importSourceForgeID,
		ForgeRemoteID: model.ForgeRemoteID(name),
		Owner:         importTestOwner,
		Name:          name,
		FullName:      importTestOwner + "/" + name,
		IsActive:      true,
	}
	require.NoError(t, s.CreateRepo(repo))
	require.NoError(t, s.PermUpsert(&model.Perm{
		UserID: user.ID, RepoID: repo.ID, Repo: repo, Pull: true, Push: true, Admin: admin,
	}))
	return repo
}

func (f *importFixture) ctx() context.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
	c.Set("store", f.store)
	c.Set("user", f.user)
	return testCtx(c)
}

func (f *importFixture) previewInput() *GetUserImportPreviewInput {
	return &GetUserImportPreviewInput{
		SourceRepoID:  f.source.ID,
		ForgeID:       importTargetForgeID,
		ForgeRemoteID: "99",
	}
}

func TestGetUserImportableRepos(t *testing.T) {
	f := newImportFixture(t)
	newImportRepo(t, f.store, f.user, "not-admin", false)

	output, err := GetUserImportableRepos(f.ctx(), nil)
	require.NoError(t, err)

	require.Len(t, output.Body, 1)
	assert.Equal(t, f.source.ID, output.Body[0].ID)
}

func TestGetUserImportPreview(t *testing.T) {
	t.Run("counts the source and the org of the target taken from the forge", func(t *testing.T) {
		f := newImportFixture(t)
		f.forge.On("Repo", mock.Anything, mock.Anything, model.ForgeRemoteID("99"), "", "").
			Return(&model.Repo{Owner: importTestOwner, Perm: &model.Perm{Admin: true}}, nil)

		output, err := GetUserImportPreview(f.ctx(), f.previewInput())
		require.NoError(t, err)

		assert.Equal(t, f.source.ID, output.Body.Repo.ID)
		assert.Equal(t, 1, output.Body.SecretCount)
		assert.Equal(t, 1, output.Body.OrgSecretCount)
		assert.Equal(t, importTestOwner, output.Body.OrgName)
	})

	t.Run("leaves out the org on the target forge", func(t *testing.T) {
		f := newImportFixture(t)
		require.NoError(t, f.store.UserForgeCreate(&model.UserForge{
			UserID: f.user.ID, ForgeID: importSourceForgeID, ForgeLogin: "alice", ForgeRemoteID: "1",
		}))
		f.forge.On("Repo", mock.Anything, mock.Anything, model.ForgeRemoteID("99"), "", "").
			Return(&model.Repo{Owner: importTestOwner, Perm: &model.Perm{Admin: true}}, nil)
		input := f.previewInput()
		input.ForgeID = importSourceForgeID

		output, err := GetUserImportPreview(f.ctx(), input)
		require.NoError(t, err)

		assert.Zero(t, output.Body.OrgSecretCount)
		assert.Empty(t, output.Body.OrgName)
	})

	t.Run("refuses a target the user does not administer on the forge", func(t *testing.T) {
		f := newImportFixture(t)
		f.forge.On("Repo", mock.Anything, mock.Anything, model.ForgeRemoteID("99"), "", "").
			Return(&model.Repo{Owner: importTestOwner, Perm: &model.Perm{Admin: false}}, nil)

		_, err := GetUserImportPreview(f.ctx(), f.previewInput())

		assertHumaStatus(t, err, http.StatusForbidden)
	})

	t.Run("refuses a source the user does not administer", func(t *testing.T) {
		f := newImportFixture(t)
		input := f.previewInput()
		input.SourceRepoID = newImportRepo(t, f.store, f.user, "not-admin", false).ID

		_, err := GetUserImportPreview(f.ctx(), input)

		assertHumaStatus(t, err, http.StatusForbidden)
	})

	t.Run("refuses a forge the user has not linked", func(t *testing.T) {
		f := newImportFixture(t)
		input := f.previewInput()
		input.ForgeID = 3

		_, err := GetUserImportPreview(f.ctx(), input)

		assertHumaStatus(t, err, http.StatusForbidden)
	})
}

func assertHumaStatus(t *testing.T, err error, status int) {
	t.Helper()
	var statusErr huma.StatusError
	require.True(t, errors.As(err, &statusErr), "got %v", err)
	assert.Equal(t, status, statusErr.GetStatus())
}
