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

package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	cache_mocks "codefloe.com/crowci/crow/v7/server/cache/mocks"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	mocks_services "codefloe.com/crowci/crow/v7/server/services/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

type userSecretFixtures struct {
	store      *store_mocks.MockStore
	forge      *forge_mocks.MockForge
	membership *cache_mocks.MockMembershipService
}

func newUserSecretFixtures(t *testing.T) *userSecretFixtures {
	t.Helper()
	gin.SetMode(gin.TestMode)

	f := &userSecretFixtures{
		store:      new(store_mocks.MockStore),
		forge:      new(forge_mocks.MockForge),
		membership: new(cache_mocks.MockMembershipService),
	}
	manager := new(mocks_services.MockManager)
	manager.On("ForgeByID", int64(42)).Return(f.forge, nil)

	oldManager, oldMembership := server.Config.Services.Manager, server.Config.Services.Membership
	t.Cleanup(func() {
		server.Config.Services.Manager = oldManager
		server.Config.Services.Membership = oldMembership
	})
	server.Config.Services.Manager = manager
	server.Config.Services.Membership = f.membership

	f.store.On("ForgeGet", int64(42)).Return(&model.Forge{ID: 42, URL: "https://forge.example"}, nil).Maybe()
	return f
}

func (f *userSecretFixtures) list(t *testing.T, user *model.User) []*model.SecretWithOrg {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
	c.Set("store", f.store)
	c.Set("user", user)

	output, err := GetUserSecretList(testCtx(c), &GetUserSecretListInput{
		PaginationParams: PaginationParams{Page: 1, PerPage: 50},
		Scope:            "user,org,global",
	})
	require.NoError(t, err)
	return output.Body
}

func (f *userSecretFixtures) withTeams(user *model.User, orgs ...*model.Org) {
	f.store.On("UserForgeList", user.ID).Return([]*model.UserForge{{
		UserID: user.ID, ForgeID: 42, AccessToken: "fresh", ForgeRemoteID: user.ForgeRemoteID,
	}}, nil)
	teams := make([]*model.Team, 0, len(orgs))
	for _, org := range orgs {
		teams = append(teams, &model.Team{Login: org.Name})
		f.store.On("OrgFindByName", org.Name, int64(42)).Return(org, nil)
	}
	f.forge.On("Teams", mock.Anything, mock.AnythingOfType("*model.User")).Return(teams, nil)
}

func TestGetUserSecretList_OnlyListsScopesTheUserManages(t *testing.T) {
	user := &model.User{ID: 1, Login: "bob", OrgID: 100, ForgeID: 42, ForgeRemoteID: "7"}
	adminOrg := &model.Org{ID: 200, Name: "org-admin", ForgeID: 42}
	memberOrg := &model.Org{ID: 201, Name: "org-member", ForgeID: 42}

	f := newUserSecretFixtures(t)
	f.withTeams(user, adminOrg, memberOrg)
	isBob := mock.MatchedBy(func(u *model.User) bool { return u.Login == "bob" && u.AccessToken == "fresh" })
	f.membership.On("Get", mock.Anything, f.forge, isBob, "org-admin").Return(&model.OrgPerm{Member: true, Admin: true}, nil)
	f.membership.On("Get", mock.Anything, f.forge, isBob, "org-member").Return(&model.OrgPerm{Member: true}, nil)

	// The mock only answers owned=true, so listing pull-only repos fails the test.
	f.store.On("RepoList", user, true, true).Return([]*model.Repo{{ID: 300}}, nil)
	f.store.On("UserSecretList", []int64{100, 200}, []int64{300}, true, "", mock.Anything).Return([]*model.Secret{}, nil)

	assert.Empty(t, f.list(t, user))
	f.store.AssertExpectations(t)
	f.membership.AssertExpectations(t)
}

func TestGetUserSecretList_SkipsOrgWhenMembershipLookupFails(t *testing.T) {
	user := &model.User{ID: 1, Login: "bob", OrgID: 100, ForgeID: 42, ForgeRemoteID: "7"}
	org := &model.Org{ID: 200, Name: "org-a", ForgeID: 42}

	f := newUserSecretFixtures(t)
	f.withTeams(user, org)
	f.membership.On("Get", mock.Anything, f.forge, mock.Anything, "org-a").Return(nil, errors.New("forge down"))
	f.store.On("RepoList", user, true, true).Return([]*model.Repo{}, nil)
	f.store.On("UserSecretList", []int64{100}, []int64{}, true, "", mock.Anything).Return([]*model.Secret{}, nil)

	assert.Empty(t, f.list(t, user))
	f.store.AssertExpectations(t)
}

func TestGetUserSecretList_InstanceAdminSkipsMembershipLookup(t *testing.T) {
	user := &model.User{ID: 1, Login: "root", OrgID: 100, ForgeID: 42, ForgeRemoteID: "7", Admin: true}
	org := &model.Org{ID: 200, Name: "org-a", ForgeID: 42}

	f := newUserSecretFixtures(t)
	f.withTeams(user, org)
	f.store.On("RepoList", user, true, true).Return([]*model.Repo{}, nil)
	f.store.On("UserSecretList", []int64{100, 200}, []int64{}, true, "", mock.Anything).Return([]*model.Secret{}, nil)

	assert.Empty(t, f.list(t, user))
	f.membership.AssertNotCalled(t, "Get")
}

func TestGetUserSecretList_ReportsWhichSecretsTheUserCanEdit(t *testing.T) {
	adminOrg := &model.Org{ID: 200, Name: "org-admin", ForgeID: 42}
	secrets := []*model.Secret{
		{ID: 1, Name: "personal", OrgID: 100},
		{ID: 2, Name: "org", OrgID: 200},
		{ID: 3, Name: "repo", RepoID: 300},
		{ID: 4, Name: "global"},
		{ID: 5, Name: "shared-from-repo", RepoID: 400},
		{ID: 6, Name: "shared-from-org", OrgID: 500},
	}

	tests := []struct {
		name     string
		user     *model.User
		editable []string
	}{
		{
			name:     "regular user",
			user:     &model.User{ID: 1, Login: "bob", OrgID: 100, ForgeID: 42, ForgeRemoteID: "7"},
			editable: []string{"personal", "org", "repo"},
		},
		{
			name: "secrets manager",
			user: &model.User{
				ID: 1, Login: "bob", OrgID: 100, ForgeID: 42, ForgeRemoteID: "7",
				Roles: model.JSONSliceString{string(model.RoleSecretsManager)},
			},
			editable: []string{"personal", "org", "repo", "global"},
		},
		{
			name:     "instance admin",
			user:     &model.User{ID: 1, Login: "root", OrgID: 100, ForgeID: 42, ForgeRemoteID: "7", Admin: true},
			editable: []string{"personal", "org", "repo", "global", "shared-from-repo", "shared-from-org"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newUserSecretFixtures(t)
			f.withTeams(tt.user, adminOrg)
			f.membership.On("Get", mock.Anything, f.forge, mock.Anything, "org-admin").
				Return(&model.OrgPerm{Member: true, Admin: true}, nil).Maybe()
			f.store.On("RepoList", tt.user, true, true).Return([]*model.Repo{{ID: 300}}, nil)
			f.store.On("UserSecretList", []int64{100, 200}, []int64{300}, true, "", mock.Anything).Return(secrets, nil)
			f.store.On("OrgGet", int64(100)).Return(&model.Org{ID: 100, Name: "bob", ForgeID: 42}, nil)
			f.store.On("OrgGet", int64(200)).Return(adminOrg, nil)
			f.store.On("OrgGet", int64(500)).Return(&model.Org{ID: 500, Name: "other", ForgeID: 42}, nil)
			f.store.On("GetRepo", int64(300)).Return(&model.Repo{ID: 300, FullName: "bob/app", ForgeID: 42}, nil)
			f.store.On("GetRepo", int64(400)).Return(&model.Repo{ID: 400, FullName: "alice/app", ForgeID: 42}, nil)

			editable := make([]string, 0, len(secrets))
			for _, secret := range f.list(t, tt.user) {
				if secret.CanEdit {
					editable = append(editable, secret.Name)
				}
			}
			assert.ElementsMatch(t, tt.editable, editable)
		})
	}
}
