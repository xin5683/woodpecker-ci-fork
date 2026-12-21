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

package session_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/cache"
	"codefloe.com/crowci/crow/v7/server/forge/forgejo"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	services_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

// Runs the actual membership guard with the Forgejo driver and the membership
// cache, as the org endpoints do. The HTTP fixture stands in for the forge.
func TestMustOrgMemberForgeLookup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name string
		// The status the forge gives the membership lookup. Zero stops the
		// forge before the request, so that the connection is refused.
		forgeStatus     int
		wantStatus      int
		wantContentType string
		wantBody        string
	}{
		{
			name:        "member passes",
			forgeStatus: http.StatusNoContent,
			wantStatus:  http.StatusNoContent,
		},
		{
			name:            "stranger is forbidden",
			forgeStatus:     http.StatusNotFound,
			wantStatus:      http.StatusForbidden,
			wantContentType: "text/plain; charset=utf-8",
			wantBody:        "user not authorized",
		},
		{
			name:            "forge that does not answer is reported as unreachable",
			wantStatus:      http.StatusServiceUnavailable,
			wantContentType: "application/problem+json",
			wantBody:        `{"title":"Service Unavailable","status":503,"detail":"The forge could not be reached, so your membership of this organization could not be checked. Try again later."}`,
		},
		{
			name:            "token the forge rejects is not reported as an unreachable forge",
			forgeStatus:     http.StatusUnauthorized,
			wantStatus:      http.StatusInternalServerError,
			wantContentType: "text/plain; charset=utf-8",
			wantBody:        "Internal Server Error",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := &model.User{ID: 42, Login: "machine", ForgeID: 1, ForgeRemoteID: "42"}
			org := &model.Org{ID: 3, ForgeID: 1, Name: "acme"}
			link := &model.UserForge{UserID: user.ID, ForgeID: 1, ForgeLogin: "machine", AccessToken: "fresh", Expiry: time.Now().Add(24 * time.Hour).Unix()}

			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/orgs/acme/members/machine":
					w.WriteHeader(tc.forgeStatus)
				case "/api/v1/users/machine/orgs/acme/permissions":
					_, _ = w.Write([]byte(`{"is_owner":false,"is_admin":false,"can_read":true,"can_write":false,"can_create_repository":false}`))
				default:
					assert.Fail(t, "unexpected forge request", r.URL.Path)
					w.WriteHeader(http.StatusTeapot)
				}
			}))
			defer fixture.Close()
			if tc.forgeStatus == 0 {
				fixture.Close()
			}

			driver, err := forgejo.New(forgejo.Opts{ID: 1, URL: fixture.URL})
			require.NoError(t, err)
			manager := services_mocks.NewMockManager(t)
			manager.On("ForgeByID", int64(1)).Return(driver, nil)
			oldManager, oldMembership := server.Config.Services.Manager, server.Config.Services.Membership
			server.Config.Services.Manager = manager
			server.Config.Services.Membership = cache.NewMembershipService(nil)
			defer func() {
				server.Config.Services.Manager = oldManager
				server.Config.Services.Membership = oldMembership
			}()
			db := store_mocks.NewMockStore(t)
			db.On("UserForgeGet", user.ID, int64(1)).Return(link, nil)

			router := gin.New()
			router.Use(func(c *gin.Context) {
				store.ToContext(c, db)
				c.Set("user", user)
				c.Set("org", org)
				c.Next()
			})
			router.GET("/org", session.MustOrgMember(false), func(c *gin.Context) { c.Status(http.StatusNoContent) })
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/org", nil))

			assert.Equal(t, tc.wantStatus, response.Code)
			assert.Equal(t, tc.wantContentType, response.Header().Get("Content-Type"))
			if tc.wantContentType == "application/problem+json" {
				assert.JSONEq(t, tc.wantBody, response.Body.String())
			} else {
				assert.Equal(t, tc.wantBody, response.Body.String())
			}
			assert.NotContains(t, response.Body.String(), fixture.URL, "the response must not carry the forge address of the raw error")
		})
	}
}
