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

package api_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/api"
	"codefloe.com/crowci/crow/v7/server/forge/common"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	mocks_services "codefloe.com/crowci/crow/v7/server/services/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	"codefloe.com/crowci/crow/v7/shared/token"
)

const hookSignatureHeader = "X-Test-Signature"

// signingForge is a forge that signs its webhooks, as Forgejo and Gitea do.
type signingForge struct {
	*forge_mocks.MockForge
}

func (signingForge) VerifyHook(r *http.Request, body []byte, repo *model.Repo) error {
	return common.VerifyHookSignature(r.Header, body, repo.Hash, hookSignatureHeader)
}

func signHookBody(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func hookTestRepo() *model.Repo {
	return &model.Repo{
		ID:            123,
		ForgeRemoteID: "123",
		OrgID:         5,
		Owner:         "owner",
		Name:          "name",
		FullName:      "owner/name",
		Clone:         "https://forge.example.com/owner/name.git",
		IsActive:      true,
		UserID:        123,
		Hash:          "secret-123-this-is-a-secret",
	}
}

// newHookContext returns a hook request for repo that carries a valid access
// token, and sets manager as the service manager for the test.
func newHookContext(t *testing.T, manager *mocks_services.MockManager, _store *store_mocks.MockStore, repo *model.Repo, body string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)

	originalManager := server.Config.Services.Manager
	server.Config.Services.Manager = manager
	t.Cleanup(func() { server.Config.Services.Manager = originalManager })

	repoToken := token.New(token.HookToken)
	repoToken.Set("repo-id", fmt.Sprintf("%d", repo.ID))
	signedToken, err := repoToken.Sign(repo.Hash)
	require.NoError(t, err)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("store", _store)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/hook", strings.NewReader(body))
	c.Request.Header.Set("Authorization", "Bearer "+signedToken)
	return c
}

func TestHookSignature(t *testing.T) {
	const body = `{"ref":"refs/heads/main"}`
	secret := hookTestRepo().Hash

	tests := []struct {
		name       string
		signature  string
		wantStatus int
	}{
		{name: "valid signature is accepted", signature: signHookBody(secret, body), wantStatus: http.StatusNoContent},
		{name: "missing signature is rejected", signature: "", wantStatus: http.StatusUnauthorized},
		{name: "signature of another body is rejected", signature: signHookBody(secret, body+" "), wantStatus: http.StatusUnauthorized},
		{name: "signature with another secret is rejected", signature: signHookBody("other", body), wantStatus: http.StatusUnauthorized},
		{name: "malformed signature is rejected", signature: "not-hex", wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_manager := new(mocks_services.MockManager)
			_forge := new(forge_mocks.MockForge)
			_store := new(store_mocks.MockStore)
			repo := hookTestRepo()
			user := &model.User{ID: repo.UserID}

			c := newHookContext(t, _manager, _store, repo, body)
			if tt.signature != "" {
				c.Request.Header.Set(hookSignatureHeader, tt.signature)
			}

			_manager.On("ForgeFromRepo", repo).Return(signingForge{_forge}, nil)
			_store.On("GetRepo", repo.ID).Return(repo, nil)

			accepted := tt.wantStatus != http.StatusUnauthorized
			if accepted {
				// Pull requests are disabled for the repo, so the hook ends
				// once the repo is stored.
				pipeline := &model.Pipeline{RepoID: repo.ID, Event: model.EventPull}
				_forge.On("Hook", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					req, ok := args.Get(1).(*http.Request)
					require.True(t, ok)
					got, err := io.ReadAll(req.Body)
					require.NoError(t, err)
					assert.Equal(t, body, string(got), "the forge driver must still see the whole body")
				}).Return(repo, pipeline, nil)
				_store.On("GetUser", user.ID).Return(user, nil)
				_store.On("UserForgeGet", user.ID, repo.ForgeID).Return(nil, nil)
				_store.On("OrgGet", repo.OrgID).Return(&model.Org{ID: repo.OrgID, Name: repo.Owner}, nil)
				_store.On("UpdateRepo", repo).Return(nil)
			}

			api.PostHook(c)

			assert.Equal(t, tt.wantStatus, c.Writer.Status())
			if accepted {
				_forge.AssertCalled(t, "Hook", mock.Anything, mock.Anything)
			} else {
				_forge.AssertNotCalled(t, "Hook", mock.Anything, mock.Anything)
				_store.AssertNotCalled(t, "UpdateRepo", mock.Anything)
			}
		})
	}
}

func TestHookConfirmsRepoChangeWithForge(t *testing.T) {
	const otherOrgID = int64(9)

	moved := func() *model.Repo {
		repo := hookTestRepo()
		repo.Owner = "other"
		repo.FullName = "other/name"
		repo.Clone = "https://forge.example.com/other/name.git"
		return repo
	}

	tests := []struct {
		name string
		// fromForge is what the forge answers for the repo, or nil when the
		// lookup fails.
		fromForge    *model.Repo
		wantOwner    string
		wantFullName string
		wantClone    string
		wantOrgID    int64
	}{
		{
			name:         "forge lookup fails",
			fromForge:    nil,
			wantOwner:    "owner",
			wantFullName: "owner/name",
			wantClone:    "https://forge.example.com/owner/name.git",
			wantOrgID:    5,
		},
		{
			name:         "forge still reports the stored owner",
			fromForge:    hookTestRepo(),
			wantOwner:    "owner",
			wantFullName: "owner/name",
			wantClone:    "https://forge.example.com/owner/name.git",
			wantOrgID:    5,
		},
		{
			name: "forge answers with another repo",
			fromForge: func() *model.Repo {
				repo := moved()
				repo.ForgeRemoteID = "456"
				return repo
			}(),
			wantOwner:    "owner",
			wantFullName: "owner/name",
			wantClone:    "https://forge.example.com/owner/name.git",
			wantOrgID:    5,
		},
		{
			name:         "forge confirms the new owner",
			fromForge:    moved(),
			wantOwner:    "other",
			wantFullName: "other/name",
			wantClone:    "https://forge.example.com/other/name.git",
			wantOrgID:    otherOrgID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_manager := new(mocks_services.MockManager)
			_forge := new(forge_mocks.MockForge)
			_store := new(store_mocks.MockStore)
			repo := hookTestRepo()
			user := &model.User{ID: repo.UserID}

			c := newHookContext(t, _manager, _store, repo, "")

			// Pull requests are disabled for the repo, so the hook ends once
			// the repo is stored.
			pipeline := &model.Pipeline{RepoID: repo.ID, Event: model.EventPull}
			_manager.On("ForgeFromRepo", repo).Return(_forge, nil)
			_forge.On("Hook", mock.Anything, mock.Anything).Return(moved(), pipeline, nil)
			if tt.fromForge == nil {
				_forge.On("Repo", mock.Anything, user, repo.ForgeRemoteID, "owner", "name").Return(nil, errors.New("forge unreachable"))
			} else {
				_forge.On("Repo", mock.Anything, user, repo.ForgeRemoteID, "owner", "name").Return(tt.fromForge, nil)
			}
			_store.On("GetRepo", repo.ID).Return(repo, nil)
			_store.On("GetUser", user.ID).Return(user, nil)
			_store.On("UserForgeGet", user.ID, repo.ForgeID).Return(nil, nil)
			_store.On("OrgGet", int64(5)).Return(&model.Org{ID: 5, Name: "owner"}, nil)
			_store.On("UpdateRepo", repo).Return(nil)
			confirmed := tt.wantOwner == "other"
			if confirmed {
				_store.On("CreateRedirection", &model.Redirection{RepoID: repo.ID, FullName: "owner/name"}).Return(nil)
				_store.On("OrgFindByName", "other", repo.ForgeID).Return(&model.Org{ID: otherOrgID, Name: "other"}, nil)
			}

			api.PostHook(c)

			assert.Equal(t, http.StatusNoContent, c.Writer.Status())
			assert.Equal(t, tt.wantOwner, repo.Owner)
			assert.Equal(t, "name", repo.Name)
			assert.Equal(t, tt.wantFullName, repo.FullName)
			assert.Equal(t, tt.wantClone, repo.Clone)
			assert.Equal(t, tt.wantOrgID, repo.OrgID)
			_forge.AssertCalled(t, "Repo", mock.Anything, user, repo.ForgeRemoteID, "owner", "name")
			_store.AssertCalled(t, "UpdateRepo", repo)
			if !confirmed {
				_store.AssertNotCalled(t, "CreateRedirection", mock.Anything)
				_store.AssertNotCalled(t, "OrgFindByName", mock.Anything, mock.Anything)
			}
		})
	}
}

func TestHookKeepsPayloadForUnchangedRepo(t *testing.T) {
	_manager := new(mocks_services.MockManager)
	_forge := new(forge_mocks.MockForge)
	_store := new(store_mocks.MockStore)
	repo := hookTestRepo()
	user := &model.User{ID: repo.UserID}

	fromHook := hookTestRepo()
	fromHook.Branch = "develop"

	c := newHookContext(t, _manager, _store, repo, "")

	pipeline := &model.Pipeline{RepoID: repo.ID, Event: model.EventPull}
	_manager.On("ForgeFromRepo", repo).Return(_forge, nil)
	_forge.On("Hook", mock.Anything, mock.Anything).Return(fromHook, pipeline, nil)
	_store.On("GetRepo", repo.ID).Return(repo, nil)
	_store.On("GetUser", user.ID).Return(user, nil)
	_store.On("UserForgeGet", user.ID, repo.ForgeID).Return(nil, nil)
	_store.On("OrgGet", repo.OrgID).Return(&model.Org{ID: repo.OrgID, Name: repo.Owner}, nil)
	_store.On("UpdateRepo", repo).Return(nil)

	api.PostHook(c)

	assert.Equal(t, http.StatusNoContent, c.Writer.Status())
	assert.Equal(t, "develop", repo.Branch)
	_forge.AssertNotCalled(t, "Repo", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}
