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
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"syscall"
	"testing"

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
	"codefloe.com/crowci/crow/v7/server/store"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// TestOrgMembershipLookupFailure runs every handler that asks the forge for an
// org membership with a lookup that fails. A forge that does not answer must be
// named as the cause, without its address. A forge that answers with an error
// keeps the answer the handler had before.
func TestOrgMembershipLookupFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const unreachable = "The forge could not be reached, so your membership of this organization could not be checked. Try again later."

	developer := &model.User{ID: 1, Login: "dev", ForgeID: 1}
	acme := &model.Org{ID: 2, Name: "acme", ForgeID: 1}
	// A private org with the name of the user, which is the only kind of
	// private org whose lookup asks the forge.
	namesake := &model.Org{ID: 3, Name: "dev", ForgeID: 1, Private: true}

	// problem returns the status of a handler's error and what the user is told.
	problem := func(t *testing.T, err error) (int, string) {
		t.Helper()
		var reported *huma.ErrorModel
		require.ErrorAs(t, err, &reported)
		told := reported.Detail
		for _, detail := range reported.Errors {
			told += ": " + detail.Message
		}
		return reported.Status, told
	}

	handlers := []struct {
		name string
		// call runs the handler and returns its status and what the user is told.
		call func(t *testing.T, c *gin.Context, w *httptest.ResponseRecorder) (int, string)
		// rejected is what the handler tells the user when the forge answers
		// with an error.
		rejected string
	}{
		{
			name: "GetOrgPermissions",
			call: func(t *testing.T, c *gin.Context, _ *httptest.ResponseRecorder) (int, string) {
				c.Set("org", acme)
				_, err := GetOrgPermissions(testCtx(c), &GetOrgPermissionsInput{OrgID: acme.ID})
				return problem(t, err)
			},
			rejected: "Error getting membership",
		},
		{
			name: "LookupOrg",
			call: func(t *testing.T, c *gin.Context, _ *httptest.ResponseRecorder) (int, string) {
				_, err := LookupOrg(testCtx(c), &LookupOrgInput{OrgFullName: namesake.Name})
				return problem(t, err)
			},
			rejected: "failed to check membership",
		},
		{
			name: "LookupOrgGin",
			call: func(_ *testing.T, c *gin.Context, w *httptest.ResponseRecorder) (int, string) {
				c.Params = gin.Params{{Key: "org_full_name", Value: namesake.Name}}
				LookupOrgGin(c)
				return w.Code, w.Body.String()
			},
			rejected: "failed to check membership",
		},
		{
			name: "authorizeOrgSecretAccess",
			call: func(t *testing.T, c *gin.Context, _ *httptest.ResponseRecorder) (int, string) {
				return problem(t, authorizeOrgSecretAccess(testCtx(c), store.FromContext(c), developer, acme.ID))
			},
			rejected: "failed to check org membership",
		},
	}

	lookups := []struct {
		name string
		err  error
		// wantStatus is the answer of every handler. An empty wantTold stands
		// for the handler's own message.
		wantStatus int
		wantTold   string
	}{
		{
			name: "forge that does not answer",
			err: &url.Error{
				Op:  "Get",
				URL: "https://forge.example/api/v1/orgs/acme/members/dev",
				Err: &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED},
			},
			wantStatus: http.StatusServiceUnavailable,
			wantTold:   unreachable,
		},
		{
			name:       "forge that answers with an error",
			err:        errors.New("unexpected Status: 401"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, handler := range handlers {
		for _, lookup := range lookups {
			t.Run(handler.name+"/"+lookup.name, func(t *testing.T) {
				s := new(store_mocks.MockStore)
				s.On("OrgGet", acme.ID).Return(acme, nil)
				s.On("OrgFindByName", namesake.Name, developer.ForgeID).Return(namesake, nil)
				s.On("UserForgeGet", mock.Anything, mock.Anything).Return(nil, types.RecordNotExist)

				membership := new(cache_mocks.MockMembershipService)
				membership.On("Get", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, lookup.err)

				manager := new(mocks_services.MockManager)
				manager.On("ForgeByID", mock.Anything).Return(new(forge_mocks.MockForge), nil)
				manager.On("ForgeFromUser", mock.Anything).Return(new(forge_mocks.MockForge), nil)

				oldManager, oldMembership := server.Config.Services.Manager, server.Config.Services.Membership
				t.Cleanup(func() {
					server.Config.Services.Manager = oldManager
					server.Config.Services.Membership = oldMembership
				})
				server.Config.Services.Manager = manager
				server.Config.Services.Membership = membership

				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
				c.Set("store", s)
				c.Set("user", developer)

				status, told := handler.call(t, c, w)

				membership.AssertNumberOfCalls(t, "Get", 1)
				assert.Equal(t, lookup.wantStatus, status)
				if lookup.wantTold == "" {
					assert.Contains(t, told, handler.rejected)
				} else {
					assert.Contains(t, told, lookup.wantTold)
				}
				// The address of the forge stays in the server log.
				assert.NotContains(t, told, "forge.example")
			})
		}
	}
}
