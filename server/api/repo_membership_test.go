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
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"codefloe.com/crowci/crow/v7/server"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	mocks_services "codefloe.com/crowci/crow/v7/server/services/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

// A session started before the user joined an org, or before the upgrade that
// added repo list membership, must still list the org's repos: the repo list
// syncs membership from the forge itself, at most once per interval.
func TestSyncRepoMembershipIfStale(t *testing.T) {
	user := &model.User{ID: 4711, Login: "joe", Admin: true}
	repoMembershipSynced.Delete(user.ID)
	t.Cleanup(func() { repoMembershipSynced.Delete(user.ID) })

	orgRepo := &model.Repo{ID: 7, ForgeID: 1, ForgeRemoteID: "70", FullName: "org/repo", IsActive: true}
	forgeRepo := &model.Repo{ForgeRemoteID: "70", Perm: &model.Perm{Pull: true, Push: true}}

	_manager := mocks_services.NewMockManager(t)
	_forge := forge_mocks.NewMockForge(t)
	_store := store_mocks.NewMockStore(t)
	prevManager := server.Config.Services.Manager
	server.Config.Services.Manager = _manager
	t.Cleanup(func() { server.Config.Services.Manager = prevManager })

	_store.On("UserForgeList", user.ID).Return([]*model.UserForge{{UserID: user.ID, ForgeID: 1, AccessToken: "token"}}, nil).Once()
	_manager.On("ForgeByID", int64(1)).Return(_forge, nil).Once()
	_forge.On("Repos", mock.Anything, mock.Anything).Return([]*model.Repo{forgeRepo}, nil).Once()
	_store.On("GetRepoByForgeAndRemoteID", int64(1), model.ForgeRemoteID("70")).Return(orgRepo, nil).Once()
	_store.On("PermUpsert", mock.MatchedBy(func(p *model.Perm) bool {
		return p.UserID == user.ID && p.RepoID == orgRepo.ID && p.Member
	})).Return(nil).Once()
	_store.On("PermResetMembership", user.ID, int64(1), []int64{orgRepo.ID}).Return(nil).Once()

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/api/v1/user/repos/active", nil)

	syncRepoMembershipIfStale(c, user, _store)
	// Within the interval the forge is not asked again; the mocks allow one call each.
	syncRepoMembershipIfStale(c, user, _store)

	assert.True(t, repoMembershipFresh(user.ID))
}
