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
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func TestGetUserRegistryList_UsesUserForgeTokenForOrgScope(t *testing.T) {
	gin.SetMode(gin.TestMode)

	user := &model.User{
		ID:           1,
		Login:        "testuser",
		OrgID:        100,
		ForgeID:      42,
		AccessToken:  "stale-token",
		RefreshToken: "stale-refresh",
	}

	userForge := &model.UserForge{
		UserID:       1,
		ForgeID:      42,
		AccessToken:  "fresh-token",
		RefreshToken: "fresh-refresh",
		Expiry:       12345,
	}

	org := &model.Org{
		ID:      200,
		Name:    "org-a",
		ForgeID: 42,
	}

	mockStore := new(store_mocks.MockStore)
	mockForge := new(forge_mocks.MockForge)
	mockManager := new(mocks_services.MockManager)

	oldManager, oldMembership := server.Config.Services.Manager, server.Config.Services.Membership
	t.Cleanup(func() {
		server.Config.Services.Manager = oldManager
		server.Config.Services.Membership = oldMembership
	})
	server.Config.Services.Manager = mockManager
	mockMembership := new(cache_mocks.MockMembershipService)
	server.Config.Services.Membership = mockMembership
	mockMembership.On("Get", mock.Anything, mockForge, mock.Anything, "org-a").Return(&model.OrgPerm{Member: true, Admin: true}, nil)

	mockManager.On("ForgeFromUser", user).Return(mockForge, nil)
	mockStore.On("UserForgeGet", user.ID, user.ForgeID).Return(userForge, nil)
	mockForge.On("Teams", mock.Anything, mock.AnythingOfType("*model.User")).Run(func(args mock.Arguments) {
		forgeUser, ok := args.Get(1).(*model.User)
		require.True(t, ok)
		require.NotNil(t, forgeUser)
		assert.Equal(t, user.ID, forgeUser.ID)
		assert.Equal(t, user.ForgeID, forgeUser.ForgeID)
		assert.Equal(t, "fresh-token", forgeUser.AccessToken)
		assert.Equal(t, "fresh-refresh", forgeUser.RefreshToken)
		assert.Equal(t, int64(12345), forgeUser.Expiry)
	}).Return([]*model.Team{{Login: "org-a"}}, nil)
	mockStore.On("OrgFindByName", "org-a", user.ForgeID).Return(org, nil)
	mockStore.On("UserRegistryList", []int64{org.ID}, false, "", mock.MatchedBy(func(p *model.ListOptions) bool {
		return p != nil && p.Page == 1 && p.PerPage == 50
	})).Return([]*model.Registry{}, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
	c.Set("store", mockStore)
	c.Set("user", user)

	output, err := GetUserRegistryList(testCtx(c), &GetUserRegistryListInput{
		PaginationParams: PaginationParams{Page: 1, PerPage: 50},
		Scope:            "org",
	})
	require.NoError(t, err)
	require.NotNil(t, output)
	assert.Empty(t, output.Body)
}

func TestGetUserRegistryList_FallsBackToSessionTokenWithoutUserForge(t *testing.T) {
	gin.SetMode(gin.TestMode)

	user := &model.User{
		ID:           1,
		Login:        "testuser",
		OrgID:        100,
		ForgeID:      42,
		AccessToken:  "session-token",
		RefreshToken: "session-refresh",
	}

	org := &model.Org{
		ID:      201,
		Name:    "org-b",
		ForgeID: 42,
	}

	mockStore := new(store_mocks.MockStore)
	mockForge := new(forge_mocks.MockForge)
	mockManager := new(mocks_services.MockManager)

	oldManager, oldMembership := server.Config.Services.Manager, server.Config.Services.Membership
	t.Cleanup(func() {
		server.Config.Services.Manager = oldManager
		server.Config.Services.Membership = oldMembership
	})
	server.Config.Services.Manager = mockManager
	mockMembership := new(cache_mocks.MockMembershipService)
	server.Config.Services.Membership = mockMembership
	mockMembership.On("Get", mock.Anything, mockForge, mock.Anything, "org-b").Return(&model.OrgPerm{Member: true, Admin: true}, nil)

	mockManager.On("ForgeFromUser", user).Return(mockForge, nil)
	mockStore.On("UserForgeGet", user.ID, user.ForgeID).Return((*model.UserForge)(nil), types.RecordNotExist)
	mockForge.On("Teams", mock.Anything, mock.AnythingOfType("*model.User")).Run(func(args mock.Arguments) {
		forgeUser, ok := args.Get(1).(*model.User)
		require.True(t, ok)
		require.NotNil(t, forgeUser)
		assert.Same(t, user, forgeUser)
		assert.Equal(t, "session-token", forgeUser.AccessToken)
		assert.Equal(t, "session-refresh", forgeUser.RefreshToken)
	}).Return([]*model.Team{{Login: "org-b"}}, nil)
	mockStore.On("OrgFindByName", "org-b", user.ForgeID).Return(org, nil)
	mockStore.On("UserRegistryList", []int64{org.ID}, false, "", mock.MatchedBy(func(p *model.ListOptions) bool {
		return p != nil && p.Page == 1 && p.PerPage == 50
	})).Return([]*model.Registry{}, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
	c.Set("store", mockStore)
	c.Set("user", user)

	output, err := GetUserRegistryList(testCtx(c), &GetUserRegistryListInput{
		PaginationParams: PaginationParams{Page: 1, PerPage: 50},
		Scope:            "org",
	})
	require.NoError(t, err)
	require.NotNil(t, output)
	assert.Empty(t, output.Body)
}

func TestGetUserRegistryList_SkipsOrgsWithoutAdminAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)

	user := &model.User{ID: 1, Login: "testuser", OrgID: 100, ForgeID: 42, AccessToken: "session-token"}
	adminOrg := &model.Org{ID: 200, Name: "org-admin", ForgeID: 42}
	memberOrg := &model.Org{ID: 201, Name: "org-member", ForgeID: 42}

	mockStore := new(store_mocks.MockStore)
	mockForge := new(forge_mocks.MockForge)
	mockManager := new(mocks_services.MockManager)
	mockMembership := new(cache_mocks.MockMembershipService)

	oldManager, oldMembership := server.Config.Services.Manager, server.Config.Services.Membership
	t.Cleanup(func() {
		server.Config.Services.Manager = oldManager
		server.Config.Services.Membership = oldMembership
	})
	server.Config.Services.Manager = mockManager
	server.Config.Services.Membership = mockMembership

	mockManager.On("ForgeFromUser", user).Return(mockForge, nil)
	mockStore.On("UserForgeGet", user.ID, user.ForgeID).Return((*model.UserForge)(nil), types.RecordNotExist)
	mockForge.On("Teams", mock.Anything, mock.AnythingOfType("*model.User")).
		Return([]*model.Team{{Login: "org-admin"}, {Login: "org-member"}}, nil)
	mockStore.On("OrgFindByName", "org-admin", user.ForgeID).Return(adminOrg, nil)
	mockStore.On("OrgFindByName", "org-member", user.ForgeID).Return(memberOrg, nil)
	mockMembership.On("Get", mock.Anything, mockForge, user, "org-admin").Return(&model.OrgPerm{Member: true, Admin: true}, nil)
	mockMembership.On("Get", mock.Anything, mockForge, user, "org-member").Return(&model.OrgPerm{Member: true}, nil)
	mockStore.On("UserRegistryList", []int64{adminOrg.ID}, false, "", mock.Anything).Return([]*model.Registry{}, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
	c.Set("store", mockStore)
	c.Set("user", user)

	output, err := GetUserRegistryList(testCtx(c), &GetUserRegistryListInput{
		PaginationParams: PaginationParams{Page: 1, PerPage: 50},
		Scope:            "org",
	})
	require.NoError(t, err)
	assert.Empty(t, output.Body)
	mockStore.AssertExpectations(t)
}
