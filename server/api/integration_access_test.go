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
	"encoding/json"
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
	"codefloe.com/crowci/crow/v7/server/model"
	integration_mocks "codefloe.com/crowci/crow/v7/server/services/integration/mocks"
	mocks_services "codefloe.com/crowci/crow/v7/server/services/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// integrationFixture serves integration 7, owned by user 1, with a vault config.
func integrationFixture(t *testing.T) *integration_mocks.MockService {
	t.Helper()
	gin.SetMode(gin.TestMode)

	svc := integration_mocks.NewMockService(t)
	owned := func() *model.Integration {
		return &model.Integration{ID: 7, UserID: 1, Name: "vault", Type: model.IntegrationTypeVault, Config: `{"address":"https://vault","auth_method":"token","token":"t"}`, IsActive: true}
	}
	svc.On("IntegrationFind", int64(1), int64(7)).Return(func(int64, int64) (*model.Integration, error) { return owned(), nil }).Maybe()
	svc.On("IntegrationFind", mock.Anything, int64(7)).Return(nil, model.ErrIntegrationNotFound).Maybe()
	svc.On("IntegrationFindByID", int64(7)).Return(func(int64) (*model.Integration, error) { return owned(), nil }).Maybe()

	s := store_mocks.NewMockStore(t)
	s.On("GetUser", int64(2)).Return(&model.User{ID: 2, Login: "bot"}, nil).Maybe()
	s.On("GetUser", int64(99)).Return(nil, types.RecordNotExist).Maybe()

	manager := mocks_services.NewMockManager(t)
	manager.On("Store").Return(s).Maybe()

	oldManager, oldService := server.Config.Services.Manager, server.Config.Services.IntegrationService
	t.Cleanup(func() {
		server.Config.Services.Manager = oldManager
		server.Config.Services.IntegrationService = oldService
	})
	server.Config.Services.Manager = manager
	server.Config.Services.IntegrationService = svc

	return svc
}

func integrationTestCtx(user *model.User) context.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("user", user)
	return testCtx(c)
}

func requireStatus(t *testing.T, err error, status int) {
	t.Helper()
	var se *huma.ErrorModel
	require.True(t, errors.As(err, &se), "expected a huma error, got %v", err)
	assert.Equal(t, status, se.Status)
}

func TestGetIntegrationOfAnotherUser(t *testing.T) {
	integrationFixture(t)

	_, err := GetIntegration(integrationTestCtx(&model.User{ID: 3}), &GetIntegrationInput{IntegrationID: 7})
	requireStatus(t, err, http.StatusNotFound)

	out, err := GetIntegration(integrationTestCtx(&model.User{ID: 1}), &GetIntegrationInput{IntegrationID: 7})
	require.NoError(t, err)
	assert.Equal(t, int64(7), out.Body.ID)
	assert.NotContains(t, out.Body.Config, `"token":"t"`)

	out, err = GetIntegration(integrationTestCtx(&model.User{ID: 5, Admin: true}), &GetIntegrationInput{IntegrationID: 7})
	require.NoError(t, err)
	assert.Equal(t, int64(1), out.Body.UserID)
}

func TestDeleteIntegration(t *testing.T) {
	t.Run("another user gets not found", func(t *testing.T) {
		svc := integrationFixture(t)
		_, err := DeleteIntegration(integrationTestCtx(&model.User{ID: 3}), &DeleteIntegrationInput{IntegrationID: 7})
		requireStatus(t, err, http.StatusNotFound)
		svc.AssertNotCalled(t, "IntegrationDelete", mock.Anything, mock.Anything)
	})

	t.Run("an admin deletes the integration of another user", func(t *testing.T) {
		svc := integrationFixture(t)
		svc.On("IntegrationDelete", int64(1), int64(7)).Return(nil).Once()
		_, err := DeleteIntegration(integrationTestCtx(&model.User{ID: 5, Admin: true}), &DeleteIntegrationInput{IntegrationID: 7})
		require.NoError(t, err)
	})
}

func TestPatchIntegrationOwner(t *testing.T) {
	newOwner := int64(2)
	missingUser := int64(99)
	ownID := int64(1)

	tests := []struct {
		name       string
		user       *model.User
		userID     *int64
		wantStatus int
		wantOwner  int64
	}{
		{name: "admin transfers to another user", user: &model.User{ID: 5, Admin: true}, userID: &newOwner, wantOwner: 2},
		{name: "admin edits without transferring", user: &model.User{ID: 5, Admin: true}, wantOwner: 1},
		{name: "owner cannot transfer", user: &model.User{ID: 1}, userID: &newOwner, wantStatus: http.StatusForbidden},
		{name: "owner sends their own ID", user: &model.User{ID: 1}, userID: &ownID, wantOwner: 1},
		{name: "transfer to a missing user", user: &model.User{ID: 5, Admin: true}, userID: &missingUser, wantStatus: http.StatusBadRequest},
		{name: "another user gets not found", user: &model.User{ID: 3}, userID: &newOwner, wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := integrationFixture(t)
			if tt.wantStatus == 0 {
				svc.On("IntegrationUpdate", mock.MatchedBy(func(i *model.Integration) bool {
					return i.ID == 7 && i.UserID == tt.wantOwner
				})).Return(nil).Once()
			}

			out, err := PatchIntegration(integrationTestCtx(tt.user), &PatchIntegrationInput{
				IntegrationID: 7,
				Body:          PatchIntegrationBody{UserID: tt.userID, IsActive: true},
			})
			if tt.wantStatus != 0 {
				requireStatus(t, err, tt.wantStatus)
				svc.AssertNotCalled(t, "IntegrationUpdate", mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantOwner, out.Body.UserID)
		})
	}
}

func TestPatchIntegrationWithUnreadableConfig(t *testing.T) {
	setup := func(t *testing.T) *integration_mocks.MockService {
		t.Helper()
		svc := integration_mocks.NewMockService(t)
		svc.On("IntegrationFind", int64(1), int64(8)).Return(&model.Integration{ID: 8, UserID: 1, Name: "vault", Type: model.IntegrationTypeVault, IsActive: true, ConfigUnreadable: true}, nil).Once()
		old := server.Config.Services.IntegrationService
		t.Cleanup(func() { server.Config.Services.IntegrationService = old })
		server.Config.Services.IntegrationService = svc
		return svc
	}

	t.Run("without a config", func(t *testing.T) {
		svc := setup(t)
		_, err := PatchIntegration(integrationTestCtx(&model.User{ID: 1}), &PatchIntegrationInput{IntegrationID: 8, Body: PatchIntegrationBody{IsActive: false}})
		requireStatus(t, err, http.StatusConflict)
		svc.AssertNotCalled(t, "IntegrationUpdate", mock.Anything)
	})

	t.Run("redacted placeholders are not stored", func(t *testing.T) {
		svc := setup(t)
		svc.On("IntegrationUpdate", mock.MatchedBy(func(i *model.Integration) bool {
			var cfg model.VaultConfig
			return json.Unmarshal([]byte(i.Config), &cfg) == nil && cfg.SecretID == "" && cfg.RoleID == "role"
		})).Return(nil).Once()
		_, err := PatchIntegration(integrationTestCtx(&model.User{ID: 1}), &PatchIntegrationInput{IntegrationID: 8, Body: PatchIntegrationBody{
			Config:   `{"address":"https://vault","auth_method":"approle","role_id":"role","secret_id":"***"}`,
			IsActive: true,
		}})
		require.NoError(t, err)
	})
}
