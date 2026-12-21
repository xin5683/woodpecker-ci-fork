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

package push

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// relayAnswering returns a relay that answers with the given statuses in
// order, repeating the last one, and counts the requests.
func relayAnswering(t *testing.T, statuses ...int) (*Client, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := int(calls.Add(1)) - 1
		w.WriteHeader(statuses[min(n, len(statuses)-1)])
	}))
	t.Cleanup(srv.Close)
	c := NewClient(srv.URL)
	c.retryWait = 0
	return c, &calls
}

func TestClientSendsPayload(t *testing.T) {
	var got Payload
	var header http.Header
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, header = r.URL.Path, r.Header.Clone()
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	p := &Payload{DeviceToken: "ab", Platform: "ios", Kind: KindFailure, Title: "t", Body: "b", URL: "https://ci/repos/1/pipeline/2", CollapseID: "c"}
	require.NoError(t, NewClient(srv.URL+"/").Send(t.Context(), p))
	assert.Equal(t, "/v1/push", path)
	assert.Equal(t, *p, got)
	assert.Equal(t, "application/json", header.Get("Content-Type"))
	assert.Regexp(t, `^crow/.+`, header.Get("User-Agent"))
	assert.Empty(t, header.Get("Authorization"))
}

func TestClientRetriesOnceOnServerError(t *testing.T) {
	c, calls := relayAnswering(t, http.StatusBadGateway, http.StatusAccepted)
	require.NoError(t, c.Send(t.Context(), &Payload{}))
	assert.Equal(t, int32(2), calls.Load())

	c, calls = relayAnswering(t, http.StatusServiceUnavailable)
	require.Error(t, c.Send(t.Context(), &Payload{}))
	assert.Equal(t, int32(2), calls.Load(), "only one retry")
}

func TestClientDoesNotRetryClientErrors(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusTooManyRequests} {
		c, calls := relayAnswering(t, status)
		require.Error(t, c.Send(t.Context(), &Payload{}))
		assert.Equal(t, int32(1), calls.Load())
	}
}

func TestClientReportsGoneDevice(t *testing.T) {
	c, calls := relayAnswering(t, http.StatusGone)
	require.ErrorIs(t, c.Send(t.Context(), &Payload{}), ErrDeviceGone)
	assert.Equal(t, int32(1), calls.Load())
}

func TestClientRetriesNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	c := NewClient(url)
	c.retryWait = 0
	require.Error(t, c.Send(t.Context(), &Payload{}))
}
