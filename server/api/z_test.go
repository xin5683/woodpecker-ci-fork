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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/services/push"
)

func TestVersionAppLinks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	orig := server.Config.Server.AppLinkBase
	defer func() { server.Config.Server.AppLinkBase = orig }()

	call := func() map[string]any {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/version", nil)
		Version(c)
		require.Equal(t, http.StatusOK, w.Code)
		body := map[string]any{}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		return body
	}

	server.Config.Server.AppLinkBase = ""
	body := call()
	_, ok := body["app_links"]
	assert.False(t, ok, "no app_links field while app links are off")
	assert.Equal(t, true, body["app_login"], "browser sign-in for the mobile app is always offered")

	server.Config.Server.AppLinkBase = "https://crowci.com/o/"
	assert.Equal(t, "https://crowci.com/o/", call()["app_links"])
}

func TestVersionPush(t *testing.T) {
	gin.SetMode(gin.TestMode)
	orig := server.Config.Services.Push
	defer func() { server.Config.Services.Push = orig }()

	call := func() map[string]any {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/version", nil)
		Version(c)
		require.Equal(t, http.StatusOK, w.Code)
		body := map[string]any{}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		return body
	}

	server.Config.Services.Push = nil
	_, ok := call()["push"]
	assert.False(t, ok, "no push field while push is off")

	svc := push.New(t.Context(), nil, push.Config{RelayURL: "http://relay.invalid"})
	defer svc.Close()
	server.Config.Services.Push = svc
	assert.Equal(t, true, call()["push"])
}
