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

package podman

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.podman.io/podman/v6/pkg/bindings"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

const pullComplete = `{"images":["test"]}`

func TestForcedPullFailures(t *testing.T) {
	for _, credentials := range []backend.Auth{{}, {Username: "user", Password: "password"}} {
		t.Run(fmt.Sprintf("credentials=%t", credentials.Password != ""), func(t *testing.T) {
			for _, tc := range []struct {
				name          string
				status        int
				body, message string
			}{
				{name: "stream error", status: 200, body: `{"error":"manifest unknown"}`, message: "manifest unknown"},
				{name: "truncated stream", status: 200, body: `{"stream":`, message: "unexpected EOF"},
				{name: "HTTP error", status: 503, body: `{"message":"registry unavailable","response":503}`, message: "registry unavailable"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					e, daemon := newPullTestBackend(t, tc.status, tc.body, true)
					err := e.StartStep(t.Context(), &backend.Step{Image: "example:latest", Pull: true, AuthConfig: credentials}, "test")
					require.ErrorContains(t, err, tc.message)
					assert.ErrorContains(t, err, "example:latest")
					assert.EqualValues(t, 1, daemon.pulls.Load())
					assert.Zero(t, daemon.creates.Load(), "failed pull must not use the cached image")
					assert.Zero(t, daemon.starts.Load())
				})
			}
		})
	}
}

func TestSuccessfulPullAllowsExecution(t *testing.T) {
	e, daemon := newPullTestBackend(t, 200, pullComplete, false)
	require.NoError(t, e.StartStep(t.Context(), &backend.Step{Image: "example:latest", Pull: true}, "test"))
	assert.EqualValues(t, 1, daemon.pulls.Load())
	assert.EqualValues(t, 1, daemon.starts.Load())
}

func TestCachedImageWithoutForcedPull(t *testing.T) {
	e, daemon := newPullTestBackend(t, 503, `{"message":"registry unavailable","response":503}`, true)
	require.NoError(t, e.StartStep(t.Context(), &backend.Step{Image: "example:latest"}, "test"))
	assert.Zero(t, daemon.pulls.Load())
	assert.EqualValues(t, 1, daemon.starts.Load())
}

func TestMissingImagePull(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		e, daemon := newPullTestBackend(t, 200, pullComplete, false)
		require.NoError(t, e.StartStep(t.Context(), &backend.Step{Image: "example:latest"}, "test"))
		assert.EqualValues(t, 1, daemon.pulls.Load())
		assert.EqualValues(t, 2, daemon.creates.Load())
		assert.EqualValues(t, 1, daemon.starts.Load())
	})
	t.Run("failure", func(t *testing.T) {
		e, daemon := newPullTestBackend(t, 200, `{"error":"manifest unknown"}`, false)
		require.ErrorContains(t, e.StartStep(t.Context(), &backend.Step{Image: "example:latest"}, "test"), "manifest unknown")
		assert.EqualValues(t, 1, daemon.pulls.Load())
		assert.EqualValues(t, 1, daemon.creates.Load())
		assert.Zero(t, daemon.starts.Load())
	})
}

type pullTestDaemon struct{ pulls, creates, starts atomic.Int64 }

// Use the real bindings and stream decoder against an HTTP Podman service fixture.
func newPullTestBackend(t *testing.T, status int, body string, cached bool) (*podman, *pullTestDaemon) {
	t.Helper()
	daemon := &pullTestDaemon{}
	var available atomic.Bool
	available.Store(cached)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			w.Header().Set("Libpod-API-Version", "6.1.0")
		case strings.HasSuffix(r.URL.Path, "/images/pull"):
			daemon.pulls.Add(1)
			if body == pullComplete {
				available.Store(true)
			}
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		case strings.HasSuffix(r.URL.Path, "/containers/create"):
			daemon.creates.Add(1)
			if !available.Load() {
				w.WriteHeader(404)
				fmt.Fprint(w, `{"message":"image not known","response":404}`)
				return
			}
			w.WriteHeader(201)
			fmt.Fprint(w, `{"Id":"test"}`)
		case strings.HasSuffix(r.URL.Path, "/start"):
			daemon.starts.Add(1)
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	t.Cleanup(server.Close)
	conn, err := bindings.NewConnection(t.Context(), strings.Replace(server.URL, "http://", "tcp://", 1))
	require.NoError(t, err)
	return &podman{conn: conn, osType: "linux"}, daemon
}
