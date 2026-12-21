// Copyright 2026 Crow CI Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package instances

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDetectForgeHosts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/forges", r.URL.Path)
		assert.Empty(t, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`[{"id":1,"type":"forgejo","url":"https://CodeFloe.com"},{"id":2,"type":"github","url":"https://github.com/"},{"id":3,"type":"gitea","url":"https://codefloe.com/"}]`))
	}))
	defer srv.Close()

	hosts, err := DetectForgeHosts(t.Context(), srv.Client(), srv.URL+"/")
	require.NoError(t, err)
	assert.Equal(t, []string{"codefloe.com", "github.com"}, hosts)
}

func TestDetectForgeHostsPrefersPublicOAuthHost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"type":"forgejo","url":"http://forgejo-http.forgejo.svc.cluster.local:3000/","oauth_host":"https://git.example.com/"}]`))
	}))
	defer srv.Close()

	hosts, err := DetectForgeHosts(t.Context(), srv.Client(), srv.URL)
	require.NoError(t, err)
	assert.Equal(t, []string{"git.example.com", "forgejo-http.forgejo.svc.cluster.local"}, hosts)
}

func TestDetectForgeHostsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	_, err := DetectForgeHosts(t.Context(), srv.Client(), srv.URL)
	assert.ErrorContains(t, err, "404")
}
