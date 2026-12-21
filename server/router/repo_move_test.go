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

package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	services_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
)

// A repository admin moves a repository to a new name. The forge's permission
// for the target has no user and repo, which the store refuses, see #1798.
func TestMoveRepoStoresCallerPermission(t *testing.T) {
	s, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	require.NoError(t, s.Migrate(context.Background(), false))
	t.Cleanup(func() { _ = s.Close() })

	const forgeID = int64(1)
	owner := &model.User{
		Login: "owner", Hash: "owner-hash", ForgeID: forgeID, ForgeRemoteID: "1",
		AccessToken: "owner-token", Expiry: time.Now().Add(time.Hour).Unix(),
	}
	require.NoError(t, s.CreateUser(owner))
	require.NoError(t, s.UserForgeCreate(&model.UserForge{
		UserID: owner.ID, ForgeID: forgeID, ForgeRemoteID: owner.ForgeRemoteID, IsPrimary: true,
		AccessToken: owner.AccessToken, Expiry: owner.Expiry, ForgeLogin: owner.Login, LinkedAt: time.Now().Unix(),
	}))
	org := &model.Org{Name: "org", ForgeID: forgeID}
	require.NoError(t, s.OrgCreate(org))
	repo := &model.Repo{
		ForgeID: forgeID, ForgeRemoteID: "10", Owner: "org", Name: "repo", FullName: "org/repo",
		OrgID: org.ID, UserID: owner.ID, Hash: "repo-hash", IsActive: true, IsSCMPrivate: true,
		Visibility: model.VisibilityPrivate,
	}
	require.NoError(t, s.CreateRepo(repo))
	// Synced now, so the route guard does not ask the forge again.
	require.NoError(t, s.PermUpsert(&model.Perm{
		UserID: owner.ID, RepoID: repo.ID, Repo: repo, Pull: true, Push: true, Admin: true,
		Synced: time.Now().Unix(),
	}))

	f := forge_mocks.NewMockForge(t)
	f.On("Repo", mock.Anything, mock.Anything, model.ForgeRemoteID(""), "org", "renamed").
		Return(&model.Repo{
			ForgeRemoteID: repo.ForgeRemoteID, Owner: "org", Name: "renamed", FullName: "org/renamed",
			IsSCMPrivate: true, Perm: &model.Perm{Pull: true, Push: true, Admin: true},
		}, nil)
	f.On("Deactivate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	f.On("Activate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	manager := services_mocks.NewMockManager(t)
	manager.On("ForgeFromRepo", mock.Anything).Return(f, nil).Maybe()
	manager.On("ForgeByID", forgeID).Return(f, nil).Maybe()

	prev := server.Config.Services
	server.Config.Services.Manager = manager
	t.Cleanup(func() { server.Config.Services = prev })

	req := httptest.NewRequest(http.MethodPost, repoPath(repo, "/move?to=org/renamed"), strings.NewReader(""))
	w := httptest.NewRecorder()
	newTestEngine(t, s, owner, nil).ServeHTTP(w, req)

	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	got, err := s.GetRepo(repo.ID)
	require.NoError(t, err)
	assert.Equal(t, "org/renamed", got.FullName)
	perm, err := s.PermFind(owner, got)
	require.NoError(t, err)
	assert.True(t, perm.Admin)
	assert.Equal(t, repo.ID, perm.RepoID)
	assert.Positive(t, perm.Synced)
}
