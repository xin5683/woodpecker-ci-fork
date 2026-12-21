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
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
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

// The accessTokenOrgFixture models the orgs a token can be limited to. The
// developer (user 1) owns personal org 10, is a plain member of org 20 and an
// owner of org 30, and has nothing to do with org 40 or with personal org 11 of
// another user. Their account on the linked forge 2 owns the namespace of org 12
// and is a member of org 60. The membership of org 50 cannot be looked up, the
// forge of org 70 is unknown, and org 99 does not exist.
func accessTokenOrgFixture(t *testing.T) (*store_mocks.MockStore, *cache_mocks.MockMembershipService) {
	t.Helper()

	s := new(store_mocks.MockStore)
	for _, o := range []*model.Org{
		{ID: 10, Name: "dev", ForgeID: 1, IsUser: true},
		{ID: 11, Name: "other", ForgeID: 1, IsUser: true},
		{ID: 12, Name: "dev-elsewhere", ForgeID: 2, IsUser: true},
		{ID: 20, Name: "member-org", ForgeID: 1},
		{ID: 30, Name: "owner-org", ForgeID: 1},
		{ID: 40, Name: "foreign-org", ForgeID: 1},
		{ID: 50, Name: "broken-org", ForgeID: 1},
		{ID: 60, Name: "linked-org", ForgeID: 2},
		{ID: 70, Name: "lost-forge-org", ForgeID: 3},
	} {
		s.On("OrgGet", o.ID).Return(o, nil)
	}
	s.On("OrgGet", int64(99)).Return(nil, types.RecordNotExist)
	s.On("UserForgeGet", int64(1), int64(2)).Return(&model.UserForge{
		UserID:      1,
		ForgeID:     2,
		ForgeLogin:  "dev-elsewhere",
		AccessToken: "linked-token",
	}, nil)
	s.On("UserForgeGet", mock.Anything, mock.Anything).Return(nil, types.RecordNotExist)
	s.On("AccessTokenCreate", mock.Anything).Return(nil)

	// The forge 2 only knows the developer by the token of their linked account.
	linkedAccount := mock.MatchedBy(func(u *model.User) bool {
		return u.ForgeID == 2 && u.AccessToken == "linked-token"
	})

	membership := new(cache_mocks.MockMembershipService)
	membership.On("Get", mock.Anything, mock.Anything, mock.Anything, "member-org").Return(&model.OrgPerm{Member: true}, nil)
	membership.On("Get", mock.Anything, mock.Anything, mock.Anything, "owner-org").Return(&model.OrgPerm{Member: true, Admin: true}, nil)
	membership.On("Get", mock.Anything, mock.Anything, mock.Anything, "foreign-org").Return(&model.OrgPerm{}, nil)
	membership.On("Get", mock.Anything, mock.Anything, mock.Anything, "broken-org").Return(nil, errors.New("forge unreachable"))
	membership.On("Get", mock.Anything, mock.Anything, linkedAccount, "linked-org").Return(&model.OrgPerm{Member: true}, nil)
	membership.On("Get", mock.Anything, mock.Anything, mock.Anything, "linked-org").Return(&model.OrgPerm{}, nil)

	manager := new(mocks_services.MockManager)
	manager.On("ForgeByID", int64(3)).Return(nil, errors.New("forge 3 is gone"))
	manager.On("ForgeByID", mock.Anything).Return(new(forge_mocks.MockForge), nil)

	oldManager, oldMembership := server.Config.Services.Manager, server.Config.Services.Membership
	t.Cleanup(func() {
		server.Config.Services.Manager = oldManager
		server.Config.Services.Membership = oldMembership
	})
	server.Config.Services.Manager = manager
	server.Config.Services.Membership = membership

	return s, membership
}

func TestPostAccessTokenLimitedToOrg(t *testing.T) {
	gin.SetMode(gin.TestMode)

	developer := &model.User{ID: 1, Login: "dev", Hash: "dev-hash", OrgID: 10, ForgeID: 1, AccessToken: "primary-token"}
	admin := &model.User{ID: 5, Login: "admin", Hash: "admin-hash", Admin: true}

	const (
		notMember    = "an access token can only be limited to an organization you are a member of"
		lookupFailed = "Cannot check the organization membership at the forge"
		forgeUnknown = "Cannot get forge for organization"
	)

	tests := []struct {
		name  string
		user  *model.User
		orgID int64
		// wantStatus is zero when the token is created. Otherwise the request
		// is answered with it, and wantReason is what the user is told.
		wantStatus int
		wantReason string
		// lookup tells whether the forge is asked for the membership.
		lookup bool
	}{
		{name: "owner of the org", user: developer, orgID: 30, lookup: true},
		{name: "plain member of the org", user: developer, orgID: 20, lookup: true},
		{name: "not a member of the org", user: developer, orgID: 40, wantStatus: http.StatusForbidden, wantReason: notMember, lookup: true},
		{name: "own personal org", user: developer, orgID: 10},
		{name: "own personal org on a linked forge", user: developer, orgID: 12},
		{name: "member of an org on a linked forge", user: developer, orgID: 60, lookup: true},
		{name: "personal org of another user", user: developer, orgID: 11, wantStatus: http.StatusForbidden, wantReason: notMember},
		{name: "membership lookup fails", user: developer, orgID: 50, wantStatus: http.StatusBadGateway, wantReason: lookupFailed, lookup: true},
		{name: "forge of the org is unknown", user: developer, orgID: 70, wantStatus: http.StatusInternalServerError, wantReason: forgeUnknown},
		{name: "missing org", user: developer, orgID: 99, wantStatus: http.StatusForbidden, wantReason: types.RecordNotExist.Error()},
		{name: "instance admin outside the org", user: admin, orgID: 40},
		{name: "instance admin and a personal org of another user", user: admin, orgID: 11, wantStatus: http.StatusForbidden, wantReason: notMember},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, membership := accessTokenOrgFixture(t)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set("store", s)
			c.Set("user", tt.user)

			out, err := PostAccessToken(testCtx(c), &PostAccessTokenInput{Body: CreateAccessTokenRequest{
				Name:   "ci",
				Scopes: []string{string(model.ScopeRepoRead)},
				OrgID:  tt.orgID,
			}})

			if tt.lookup {
				membership.AssertNumberOfCalls(t, "Get", 1)
			} else {
				membership.AssertNotCalled(t, "Get", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}

			if tt.wantStatus == 0 {
				require.NoError(t, err)
				assert.Equal(t, tt.orgID, out.Body.OrgID)
				assert.NotEmpty(t, out.Body.Token)
				s.AssertNumberOfCalls(t, "AccessTokenCreate", 1)
				return
			}

			var se *huma.ErrorModel
			require.True(t, errors.As(err, &se), "expected a huma error, got %v", err)
			assert.Equal(t, tt.wantStatus, se.Status)
			reason := se.Detail
			for _, detail := range se.Errors {
				reason += ": " + detail.Message
			}
			assert.Contains(t, reason, tt.wantReason)
			// What the forge or the forge setup answered stays in the server log.
			assert.NotContains(t, reason, "forge unreachable")
			assert.NotContains(t, reason, "forge 3 is gone")
			s.AssertNotCalled(t, "AccessTokenCreate", mock.Anything)
		})
	}
}

func TestPostAccessTokenLimitedToRepo(t *testing.T) {
	gin.SetMode(gin.TestMode)

	now := time.Now().Unix()
	tests := []struct {
		name      string
		admin     bool
		missing   bool
		perm      *model.Perm
		permError error
		allowed   bool
	}{
		{name: "instance admin without cached forge permission", admin: true, permError: types.RecordNotExist, allowed: true},
		{name: "instance admin with cached read permission", admin: true, perm: &model.Perm{Pull: true, Synced: now}, allowed: true},
		{name: "repository writer", perm: &model.Perm{Pull: true, Push: true, Synced: now}, allowed: true},
		{name: "repository reader", perm: &model.Perm{Pull: true, Synced: now}, allowed: true},
		{name: "no cached permission", permError: types.RecordNotExist},
		{name: "instance admin and missing repository", admin: true, missing: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := &model.User{ID: 1, Login: "issuer", Hash: "issuer-hash", Admin: tt.admin}
			repo := &model.Repo{ID: 9}
			s := new(store_mocks.MockStore)
			if tt.missing {
				s.On("GetRepo", repo.ID).Return(nil, types.RecordNotExist)
			} else {
				s.On("GetRepo", repo.ID).Return(repo, nil)
				s.On("PermFind", user, repo).Return(tt.perm, tt.permError)
				if tt.perm == nil {
					s.On("UserForgeGet", user.ID, repo.ForgeID).Return(nil, types.RecordNotExist)
				}
			}
			s.On("AccessTokenCreate", mock.Anything).Return(nil).Maybe()
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set("store", s)
			c.Set("user", user)

			out, err := PostAccessToken(testCtx(c), &PostAccessTokenInput{Body: CreateAccessTokenRequest{
				Name:   "repository automation",
				Scopes: []string{string(model.ScopeRepoAdmin)},
				RepoID: repo.ID,
			}})

			if tt.allowed {
				require.NoError(t, err)
				assert.Equal(t, repo.ID, out.Body.RepoID)
				assert.Equal(t, model.JSONSliceString{string(model.ScopeRepoAdmin)}, out.Body.Scopes)
				assert.NotEmpty(t, out.Body.Token)
				s.AssertNumberOfCalls(t, "AccessTokenCreate", 1)
			} else {
				var status huma.StatusError
				require.ErrorAs(t, err, &status)
				assert.Equal(t, http.StatusForbidden, status.GetStatus())
				s.AssertNotCalled(t, "AccessTokenCreate", mock.Anything)
			}
		})
	}
}
