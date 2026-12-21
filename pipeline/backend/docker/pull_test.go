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

package docker

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

const pullComplete = `{"id":"layer","status":"Pull complete"}`

func TestForcedPullFailures(t *testing.T) {
	for _, credentials := range []backend.Auth{{}, {Username: "user", Password: "password"}} {
		t.Run(fmt.Sprintf("credentials=%t", credentials.Password != ""), func(t *testing.T) {
			assertPullFailures(t, func(e *docker) error {
				return e.StartStep(t.Context(), &backend.Step{Image: "example:latest", Pull: true, AuthConfig: credentials}, "test")
			}, true, 0)
		})
	}
}

func TestMissingImagePullFailures(t *testing.T) {
	assertPullFailures(t, func(e *docker) error {
		return e.StartStep(t.Context(), &backend.Step{Image: "example:latest"}, "test")
	}, false, 1)
}

func TestWorkspaceImagePullFailures(t *testing.T) {
	assertPullFailures(t, func(e *docker) error {
		return e.runWorkspaceInitContainer(t.Context(), &container.Config{Image: "example:latest"}, &container.HostConfig{}, "test")
	}, false, 1)
}

func assertPullFailures(t *testing.T, start func(*docker) error, cached bool, wantCreates int64) {
	t.Helper()
	for _, tc := range []struct {
		name          string
		status        int
		body, message string
	}{
		{name: "stream error", status: 200, body: `{"errorDetail":{"message":"manifest unknown"}}`, message: "manifest unknown"},
		{name: "invalid reference", status: 400, body: `{"message":"invalid reference"}`, message: "invalid reference"},
		{name: "HTTP authentication error", status: 401, body: `{"message":"unauthorized"}`, message: "unauthorized"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, daemon := newPullTestBackend(t, tc.status, tc.body, cached)
			err := start(e)
			require.ErrorContains(t, err, tc.message)
			assert.ErrorContains(t, err, "example:latest")
			assert.EqualValues(t, 1, daemon.pulls.Load(), "one pull attempt")
			assert.Equal(t, wantCreates, daemon.creates.Load(), "no container creation after failed pull")
			assert.Zero(t, daemon.starts.Load(), "no container starts after failed pull")
			assert.Zero(t, daemon.tracker.open.Load(), "pull stream is closed")
		})
	}
}

func TestSuccessfulPullAllowsExecution(t *testing.T) {
	for _, path := range []string{"forced", "missing", "workspace"} {
		t.Run(path, func(t *testing.T) {
			e, daemon := newPullTestBackend(t, 200, pullComplete, false)
			var err error
			if path == "workspace" {
				err = e.runWorkspaceInitContainer(t.Context(), &container.Config{Image: "example:latest"}, &container.HostConfig{}, "test")
			} else {
				err = e.StartStep(t.Context(), &backend.Step{Image: "example:latest", Pull: path == "forced"}, "test")
			}
			require.NoError(t, err)
			assert.EqualValues(t, 1, daemon.pulls.Load())
			assert.EqualValues(t, 1, daemon.starts.Load(), "successful pull reaches execution")
			assert.Zero(t, daemon.tracker.open.Load())
		})
	}
}

func TestCachedImageWithoutForcedPull(t *testing.T) {
	e, daemon := newPullTestBackend(t, 503, `{"message":"registry unavailable"}`, true)
	require.NoError(t, e.StartStep(t.Context(), &backend.Step{Image: "example:latest"}, "test"))
	assert.Zero(t, daemon.pulls.Load(), "cached images need no registry access")
	assert.EqualValues(t, 1, daemon.starts.Load())
}

func TestPullProgressOutput(t *testing.T) {
	e, daemon := newPullTestBackend(t, 200, pullComplete, false)
	var output bytes.Buffer
	require.NoError(t, e.pullImage(t.Context(), "example:latest", client.ImagePullOptions{}, &output))
	assert.Contains(t, output.String(), "layer: Pull complete")
	assert.Zero(t, daemon.tracker.open.Load())
}

func TestPullPreservesErrorCauses(t *testing.T) {
	t.Run("truncated stream", func(t *testing.T) {
		e, _ := newPullTestBackend(t, 200, `{"status":`, false)
		err := e.pullImage(t.Context(), "example:latest", client.ImagePullOptions{}, io.Discard)
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	})
	t.Run("registry stream error", func(t *testing.T) {
		e, _ := newPullTestBackend(t, 200, `{"errorDetail":{"message":"manifest unknown"}}`, false)
		err := e.pullImage(t.Context(), "example:latest", client.ImagePullOptions{}, io.Discard)
		var detail *jsonstream.Error
		require.ErrorAs(t, err, &detail)
		assert.Equal(t, "manifest unknown", detail.Message)
	})
}

type pullTestDaemon struct {
	pulls, creates, starts atomic.Int64
	recoverAfter           atomic.Int64
	tracker                *trackingTransport
}

// Run the real SDK against an HTTP daemon fixture, including streamed errors after HTTP 200.
func newPullTestBackend(t *testing.T, status int, body string, cached bool) (*docker, *pullTestDaemon) {
	t.Helper()
	daemon := &pullTestDaemon{tracker: &trackingTransport{base: http.DefaultTransport}}
	var available atomic.Bool
	available.Store(cached)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/images/create"):
			assert.Zero(t, daemon.tracker.open.Load(), "previous pull stream closes before another pull")
			attempt := daemon.pulls.Add(1)
			responseStatus, responseBody := status, body
			if failures := daemon.recoverAfter.Load(); failures > 0 && attempt > failures {
				responseStatus, responseBody = http.StatusOK, pullComplete
			}
			if responseBody == pullComplete {
				available.Store(true)
			}
			w.WriteHeader(responseStatus)
			fmt.Fprint(w, responseBody)
		case strings.HasSuffix(r.URL.Path, "/containers/create"):
			daemon.creates.Add(1)
			if !available.Load() {
				w.WriteHeader(404)
				fmt.Fprint(w, `{"message":"No such image"}`)
				return
			}
			w.WriteHeader(201)
			fmt.Fprint(w, `{"Id":"test"}`)
		case strings.HasSuffix(r.URL.Path, "/start"):
			daemon.starts.Add(1)
			w.WriteHeader(204)
		case strings.HasSuffix(r.URL.Path, "/wait"):
			fmt.Fprint(w, `{"StatusCode":0}`)
		case strings.HasSuffix(r.URL.Path, "/json"):
			fmt.Fprint(w, `{"Id":"test","State":{"ExitCode":0}}`)
		case r.Method == http.MethodDelete:
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	t.Cleanup(server.Close)
	cl, err := client.New(client.WithHost(server.URL), client.WithAPIVersion("1.54"), client.WithHTTPClient(&http.Client{Transport: daemon.tracker}))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, cl.Close()) })
	return &docker{client: cl, pullRetryBaseDelay: time.Millisecond}, daemon
}

// Count successful pull-stream ownership without replacing real HTTP or SDK logic.
// HTTP error bodies remain owned by the SDK; ImagePull does not expose them.
type trackingTransport struct {
	base http.RoundTripper
	open atomic.Int64
}

func (t *trackingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := t.base.RoundTrip(r)
	if err == nil && response.StatusCode >= 200 && response.StatusCode < 300 && strings.HasSuffix(r.URL.Path, "/images/create") {
		t.open.Add(1)
		response.Body = &trackedBody{ReadCloser: response.Body, open: &t.open}
	}
	return response, err
}

type trackedBody struct {
	io.ReadCloser
	open   *atomic.Int64
	closed atomic.Bool
}

func (b *trackedBody) Close() error {
	if b.closed.CompareAndSwap(false, true) {
		b.open.Add(-1)
	}
	return b.ReadCloser.Close()
}
