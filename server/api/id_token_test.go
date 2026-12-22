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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/idtoken"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func TestIDTokenDiscoveryAndJWKS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previous := server.Config.Services.IDToken
	t.Cleanup(func() { server.Config.Services.IDToken = previous })

	s := store_mocks.NewMockStore(t)
	var keys []*model.IDTokenKey
	s.On("DistributedLockAcquire", mock.Anything, mock.Anything, mock.Anything).Return(true, nil).Maybe()
	s.On("DistributedLockRelease", mock.Anything, mock.Anything).Return(nil).Maybe()
	s.EXPECT().IDTokenKeyCreate(mock.Anything).RunAndReturn(func(key *model.IDTokenKey) error {
		stored := *key
		keys = append(keys, &stored)
		return nil
	}).Maybe()
	s.On("IDTokenKeyList").Return(func() ([]*model.IDTokenKey, error) { return keys, nil }).Maybe()
	s.On("ForgeGet", int64(1)).Return(&model.Forge{ID: 1}, nil).Maybe()
	s.On("ForgeGet", int64(9)).Return(nil, types.RecordNotExist).Maybe()

	issuer := idtoken.New(s, idtoken.Config{Host: "https://ci.example.com/crow", MaxLifetime: time.Hour, InstanceID: "test"})
	require.NoError(t, issuer.Maintain())

	serve := func(handler gin.HandlerFunc, forgeID string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		w.Header().Set("Expires", "Thu, 01 Jan 1970 00:00:00 GMT")
		c, _ := gin.CreateTestContext(w)
		c.Set("store", s)
		c.Params = gin.Params{{Key: "forge_id", Value: forgeID}}
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		handler(c)
		return w
	}

	t.Run("disabled", func(t *testing.T) {
		server.Config.Services.IDToken = nil
		assert.Equal(t, http.StatusNotFound, serve(GetIDTokenDiscovery, "1").Code)
		assert.Equal(t, http.StatusNotFound, serve(GetIDTokenJWKS, "1").Code)
	})

	server.Config.Services.IDToken = issuer

	t.Run("discovery", func(t *testing.T) {
		w := serve(GetIDTokenDiscovery, "1")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "public, max-age=300", w.Header().Get("Cache-Control"))
		assert.Empty(t, w.Header().Get("Expires"), "the no-cache middleware's header is dropped")
		var doc idtoken.Discovery
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &doc))
		assert.Equal(t, "https://ci.example.com/crow/oidc/1", doc.Issuer)
		assert.Equal(t, "https://ci.example.com/crow/oidc/1/.well-known/jwks", doc.JWKSURI)
		assert.Equal(t, []string{"RS256"}, doc.IDTokenSigningAlgValuesSupported)
		assert.Contains(t, doc.ClaimsSupported, "repository")
	})

	t.Run("jwks", func(t *testing.T) {
		w := serve(GetIDTokenJWKS, "1")
		require.Equal(t, http.StatusOK, w.Code)
		var set idtoken.JWKS
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &set))
		require.Len(t, set.Keys, 1)
		assert.Equal(t, keys[0].KID, set.Keys[0].KeyID)
		assert.Equal(t, "RSA", set.Keys[0].KeyType)
		assert.Equal(t, "AQAB", set.Keys[0].Exponent)
		assert.NotContains(t, w.Body.String(), "PRIVATE")
	})

	t.Run("unknown forge", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, serve(GetIDTokenDiscovery, "9").Code)
		assert.Equal(t, http.StatusNotFound, serve(GetIDTokenJWKS, "x").Code)
	})
}
