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

package session_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/forge/forgejo"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/router/middleware/token"
	services_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	store_types "codefloe.com/crowci/crow/v7/server/store/types"
)

// Runs the actual refresh -> permission -> read-authorization middleware and
// Forgejo driver. The HTTP fixture accepts only a fresh repository-forge token.
func TestSetPermRepositoryForgeOAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name          string
		primaryForge  int64
		primaryToken  string
		linked        bool
		linkedToken   string
		authenticated bool
		allowed       bool
		public        bool
		wantSync      bool
		wantRequests  int
	}{
		{
			name:          "canonical fresh token replaces stale legacy token",
			primaryForge:  1,
			primaryToken:  "expired-legacy",
			linked:        true,
			linkedToken:   "fresh",
			authenticated: true,
			allowed:       true,
			wantSync:      true,
			wantRequests:  1,
		},
		{
			name:          "repository forge differs from primary forge",
			primaryForge:  2,
			primaryToken:  "other-forge-secret",
			linked:        true,
			linkedToken:   "fresh",
			authenticated: true,
			allowed:       true,
			wantSync:      true,
			wantRequests:  1,
		},
		{
			name:          "ordinary primary token fallback",
			primaryForge:  1,
			primaryToken:  "fresh",
			authenticated: true,
			allowed:       true,
			wantSync:      true,
			wantRequests:  1,
		},
		{
			name:          "legacy primary token fallback",
			primaryToken:  "fresh",
			authenticated: true,
			allowed:       true,
			wantSync:      true,
			wantRequests:  1,
		},
		{
			name:          "wrong forge never receives primary token",
			primaryForge:  2,
			primaryToken:  "other-forge-secret",
			authenticated: true,
		},
		{
			name:          "missing credential grants nothing",
			primaryForge:  1,
			authenticated: true,
		},
		{
			name:          "invalid canonical credential grants nothing",
			primaryForge:  1,
			primaryToken:  "fresh",
			linked:        true,
			linkedToken:   "invalid",
			authenticated: true,
			wantRequests:  1,
		},
		{
			name:         "anonymous private repository grants nothing",
			primaryForge: 1,
			primaryToken: "fresh",
		},
		{
			name:          "public repo without credentials does not cache anonymous permissions",
			primaryForge:  2,
			primaryToken:  "other-forge-secret",
			authenticated: true,
			public:        true,
			allowed:       true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now().Unix()
			user := &model.User{ID: 42, Login: "machine", ForgeID: tc.primaryForge, AccessToken: tc.primaryToken, RefreshToken: "primary-refresh", ForgeRemoteID: "primary-account", Expiry: now - 86400}
			original := *user
			repo := &model.Repo{ID: 7, ForgeID: 1, ForgeRemoteID: "7", Owner: "org", Name: "repo", FullName: "org/repo", Visibility: model.VisibilityPrivate}
			if tc.public {
				repo.Visibility = model.VisibilityPublic
			}
			stale := &model.Perm{UserID: user.ID, RepoID: repo.ID, Synced: now - 86400}
			requests := 0
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/version" {
					_, _ = w.Write([]byte(`{"version":"1.21.0"}`))
					return
				}
				requests++
				assert.NotContains(t, r.Header.Get("Authorization"), "other-forge-secret")
				if tc.public && r.Header.Get("Authorization") == "" {
					_, _ = w.Write([]byte(`{"id":7,"name":"repo","full_name":"org/repo","owner":{"login":"org"},"private":false,"permissions":{"pull":true,"push":false,"admin":false}}`))
					return
				}
				if r.Header.Get("Authorization") != "token fresh" {
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte(`{"message":"invalid token"}`))
					return
				}
				require.Equal(t, "/api/v1/repositories/7", r.URL.Path)
				_, _ = w.Write([]byte(`{"id":7,"name":"repo","full_name":"org/repo","owner":{"login":"org"},"private":true,"permissions":{"pull":true,"push":false,"admin":false}}`))
			}))
			defer fixture.Close()
			driver, err := forgejo.New(forgejo.Opts{ID: 1, URL: fixture.URL})
			require.NoError(t, err)
			manager := services_mocks.NewMockManager(t)
			manager.On("ForgeFromRepo", repo).Return(driver, nil)
			oldManager := server.Config.Services.Manager
			server.Config.Services.Manager = manager
			defer func() { server.Config.Services.Manager = oldManager }()
			db := store_mocks.NewMockStore(t)
			if tc.authenticated {
				var links []*model.UserForge
				if tc.linked {
					links = []*model.UserForge{{UserID: user.ID, ForgeID: 1, AccessToken: tc.linkedToken, Expiry: now + 86400}}
					manager.On("ForgeByID", int64(1)).Return(driver, nil)
					db.On("UserForgeGet", user.ID, int64(1)).Return(links[0], nil).Maybe()
				} else {
					db.On("UserForgeGet", user.ID, int64(1)).Return(nil, store_types.RecordNotExist).Maybe()
				}
				db.On("UserForgeList", user.ID).Return(links, nil)
				db.On("PermFind", user, repo).Return(stale, nil)
				if tc.wantSync {
					db.On("PermUpsert", mock.MatchedBy(func(p *model.Perm) bool {
						return p.UserID == user.ID && p.RepoID == repo.ID && p.Synced >= now && p.Pull && !p.Push && !p.Admin
					})).Return(nil).Once()
				}
			}
			router := gin.New()
			router.Use(func(c *gin.Context) {
				store.ToContext(c, db)
				if tc.authenticated {
					c.Set("user", user)
				}
				c.Set("repo", repo)
				c.Next()
			})
			router.GET("/repo", token.Refresh, session.SetPerm(), session.MustPull, func(c *gin.Context) { c.Status(http.StatusNoContent) })
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/repo", nil))
			expected := http.StatusNotFound
			if tc.allowed {
				expected = http.StatusNoContent
			} else if !tc.authenticated {
				expected = http.StatusUnauthorized
			}
			assert.Equal(t, expected, response.Code)
			assert.Equal(t, original, *user, "permission lookup must not mutate the authenticated session user")
			if !tc.wantSync {
				assert.Equal(t, now-86400, stale.Synced)
			}
			if !tc.allowed {
				assert.False(t, stale.Pull)
			}
			assert.Equal(t, tc.wantRequests, requests)
		})
	}
}

func TestSetPermUsesRepositoryForgeIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().Unix()
	user := &model.User{ID: 42, Login: "machine", ForgeID: 2, ForgeRemoteID: "primary-account", AccessToken: "primary-access", RefreshToken: "primary-refresh", Expiry: now - 86400}
	original := *user
	repo := &model.Repo{ID: 7, ForgeID: 1, ForgeRemoteID: "7", Owner: "org", Name: "repo", Visibility: model.VisibilityPrivate}
	linked := &model.UserForge{UserID: user.ID, ForgeID: repo.ForgeID, ForgeRemoteID: "repository-account", AccessToken: "repo-access", RefreshToken: "repo-refresh", Expiry: now + 86400}
	db := store_mocks.NewMockStore(t)
	db.On("PermFind", user, repo).Return(&model.Perm{UserID: user.ID, RepoID: repo.ID}, nil)
	db.On("UserForgeGet", user.ID, repo.ForgeID).Return(linked, nil).Once()
	db.On("PermUpsert", mock.MatchedBy(func(p *model.Perm) bool {
		return p.UserID == user.ID && p.RepoID == repo.ID && p.Pull && p.Synced >= now
	})).Return(nil).Once()
	driver := forge_mocks.NewMockForge(t)
	driver.On("Repo", mock.Anything, mock.MatchedBy(func(u *model.User) bool {
		return u != user && u.ID == user.ID && u.AccessToken == linked.AccessToken && u.RefreshToken == linked.RefreshToken && u.Expiry == linked.Expiry && u.ForgeID == linked.ForgeID && u.ForgeRemoteID == linked.ForgeRemoteID
	}), repo.ForgeRemoteID, repo.Owner, repo.Name).Return(&model.Repo{Perm: &model.Perm{Pull: true}}, nil).Once()
	manager := services_mocks.NewMockManager(t)
	manager.On("ForgeFromRepo", repo).Return(driver, nil)
	oldManager := server.Config.Services.Manager
	server.Config.Services.Manager = manager
	t.Cleanup(func() { server.Config.Services.Manager = oldManager })
	router := gin.New()
	router.Use(func(c *gin.Context) { store.ToContext(c, db); c.Set("user", user); c.Set("repo", repo); c.Next() })
	router.GET("/repo", session.SetPerm(), session.MustPull, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/repo", nil))
	assert.Equal(t, http.StatusNoContent, response.Code)
	assert.Equal(t, original, *user)
}
