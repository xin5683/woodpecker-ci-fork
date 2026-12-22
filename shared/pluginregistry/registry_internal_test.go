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

package pluginregistry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const runTestIndex = `{"version": 1, "plugins": [{"name": "a", "image": "example/a", "manifest": {"version": 1, "name": "a"}}]}`

// indexServer serves the index after failures failed requests and counts
// the requests it gets.
func indexServer(t *testing.T, failures int32) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) <= failures {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(runTestIndex))
	}))
	t.Cleanup(srv.Close)
	return srv, &requests
}

func runAsync(ctx context.Context, r *Registry, interval time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		r.Run(ctx, interval)
		close(done)
	}()
	return done
}

func TestRunZeroIntervalLoadsOnce(t *testing.T) {
	srv, requests := indexServer(t, 0)
	r := NewRegistry(srv.URL, srv.Client())

	select {
	case <-runAsync(t.Context(), r, 0):
	case <-time.After(5 * time.Second):
		t.Fatal("Run with a zero interval did not return after loading")
	}
	assert.NotNil(t, r.Manifest("example/a"))
	assert.Equal(t, int32(1), requests.Load())
}

func TestRunRetriesFailedFirstLoad(t *testing.T) {
	srv, requests := indexServer(t, 2)
	r := NewRegistry(srv.URL, srv.Client())
	r.retryDelay = time.Millisecond

	ctx, cancel := context.WithCancelCause(t.Context())
	done := runAsync(ctx, r, time.Hour)
	require.Eventually(t, func() bool { return r.Manifest("example/a") != nil }, 5*time.Second, 5*time.Millisecond,
		"the first load is retried long before the hour-long interval")
	assert.Equal(t, int32(3), requests.Load())

	cancel(nil)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop when its context ended")
	}
}

func TestRunZeroIntervalRetriesUntilLoaded(t *testing.T) {
	srv, _ := indexServer(t, 1)
	r := NewRegistry(srv.URL, srv.Client())
	r.retryDelay = time.Millisecond

	select {
	case <-runAsync(t.Context(), r, -time.Second):
	case <-time.After(5 * time.Second):
		t.Fatal("Run with a negative interval did not return after loading")
	}
	assert.NotNil(t, r.Manifest("example/a"))
}
