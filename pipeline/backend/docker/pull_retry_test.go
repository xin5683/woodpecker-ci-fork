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
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/containerd/errdefs"
	"github.com/containerd/errdefs/pkg/errhttp"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

func TestRetryablePullError(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		retry bool
	}{
		{name: "server error", err: errhttp.ToNative(500), retry: true},
		{name: "bad gateway", err: errhttp.ToNative(502), retry: true},
		{name: "unavailable", err: errhttp.ToNative(503), retry: true},
		{name: "gateway timeout", err: errhttp.ToNative(504), retry: true},
		{name: "rate limited", err: errhttp.ToNative(429), retry: true},
		{name: "unauthorized", err: errhttp.ToNative(401)},
		{name: "forbidden", err: errhttp.ToNative(403)},
		{name: "not found", err: errhttp.ToNative(404)},
		{name: "invalid argument", err: errhttp.ToNative(400)},
		{name: "EOF", err: io.EOF, retry: true},
		{name: "flattened EOF", err: &jsonstream.Error{Message: "EOF"}, retry: true},
		{name: "truncated stream", err: io.ErrUnexpectedEOF, retry: true},
		{name: "reset", err: fmt.Errorf("read: %w", syscall.ECONNRESET), retry: true},
		{name: "refused", err: syscall.ECONNREFUSED, retry: true},
		{name: "timeout", err: &net.DNSError{IsTimeout: true}, retry: true},
		{name: "stream status", err: &jsonstream.Error{Code: 503, Message: "registry unavailable"}, retry: true},
		{name: "stream rate limit", err: &jsonstream.Error{Message: "toomanyrequests"}, retry: true},
		{name: "flattened server error", err: &jsonstream.Error{Message: "received unexpected HTTP status: 503 Service Unavailable"}, retry: true},
		{name: "stream reset", err: &jsonstream.Error{Message: "connection reset by peer"}, retry: true},
		{name: "stream denied", err: &jsonstream.Error{Message: "unauthorized: authentication required"}},
		{name: "stream missing manifest", err: &jsonstream.Error{Message: "manifest unknown"}},
		{name: "canceled", err: fmt.Errorf("read: %w", context.Canceled)},
		{name: "deadline", err: context.DeadlineExceeded},
		{name: "canceled and truncated", err: errors.Join(io.ErrUnexpectedEOF, context.Canceled)},
		{name: "unknown", err: errors.New("unrecognized daemon failure")},
		{name: "certificate", err: errors.New("x509: certificate signed by unknown authority")},
		{name: "disk full", err: errors.New("no space left on device")},
		{name: "daemon certificate failure", err: errdefs.ErrInternal.WithMessage("x509: certificate signed by unknown authority")},
		{name: "daemon disk full", err: errdefs.ErrInternal.WithMessage("no space left on device")},
	} {
		t.Run(tc.name, func(t *testing.T) { assert.Equal(t, tc.retry, retryablePullError(tc.err)) })
	}
}

func TestPullRetriesRecoverAcrossPaths(t *testing.T) {
	for _, path := range []string{"forced", "missing", "workspace"} {
		t.Run(path, func(t *testing.T) {
			e, daemon := newPullTestBackend(t, 503, `{"message":"registry unavailable"}`, false)
			daemon.recoverAfter.Store(2)
			var err error
			if path == "workspace" {
				err = e.runWorkspaceInitContainer(t.Context(), &container.Config{Image: "example:latest"}, &container.HostConfig{}, "test")
			} else {
				err = e.StartStep(t.Context(), &backend.Step{Image: "example:latest", Pull: path == "forced"}, "test")
			}
			require.NoError(t, err)
			assert.EqualValues(t, 3, daemon.pulls.Load())
			assert.EqualValues(t, 1, daemon.starts.Load())
			assert.Zero(t, daemon.tracker.open.Load())
		})
	}
}

func TestPullRetriesStreamAndRateLimitFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{name: "stream reset", status: 200, body: `{"errorDetail":{"message":"connection reset by peer"}}`},
		{name: "truncated stream", status: 200, body: `{"status":`},
		{name: "rate limited", status: 429, body: `{"message":"too many requests"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, daemon := newPullTestBackend(t, tc.status, tc.body, false)
			daemon.recoverAfter.Store(1)
			require.NoError(t, e.StartStep(t.Context(), &backend.Step{Image: "example:latest", Pull: true}, "test"))
			assert.EqualValues(t, 2, daemon.pulls.Load())
			assert.EqualValues(t, 1, daemon.starts.Load())
			assert.Zero(t, daemon.tracker.open.Load())
		})
	}
}

func TestExhaustedPullRetriesDoNotUseCachedImage(t *testing.T) {
	e, daemon := newPullTestBackend(t, 503, `{"message":"registry unavailable"}`, true)
	err := e.StartStep(t.Context(), &backend.Step{Image: "example:latest", Pull: true}, "test")
	require.ErrorContains(t, err, "attempt 3/3")
	assert.ErrorContains(t, err, "example:latest")
	assert.ErrorContains(t, err, "registry unavailable")
	assert.EqualValues(t, 3, daemon.pulls.Load())
	assert.Zero(t, daemon.creates.Load())
	assert.Zero(t, daemon.starts.Load())
	assert.Zero(t, daemon.tracker.open.Load())
}

func TestPullRetryDelays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cl := &failingPullClient{}
		var progress []string
		ctx := backend.WithStepProgress(t.Context(), func(message string) {
			assert.Equal(t, cl.attemptTimes[cl.pulls-1], time.Now(), "report retries before waiting")
			progress = append(progress, message)
		})
		err := (&docker{client: cl}).pullImage(ctx, "example:latest", client.ImagePullOptions{}, io.Discard)
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		require.Len(t, cl.attemptTimes, 3)
		assert.Equal(t, time.Second, cl.attemptTimes[1].Sub(cl.attemptTimes[0]))
		assert.Equal(t, 2*time.Second, cl.attemptTimes[2].Sub(cl.attemptTimes[1]))
		assert.Equal(t, []string{"Retrying image pull (attempt 2/3)", "Retrying image pull (attempt 3/3)"}, progress)
	})
}

func TestPullRetryCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		cl := &failingPullClient{}
		result := make(chan error, 1)
		start := time.Now()
		go func() {
			result <- (&docker{client: cl}).pullImage(ctx, "example:latest", client.ImagePullOptions{}, io.Discard)
		}()
		// With the synchronous client below, the retry timer is the only pending work.
		synctest.Wait()
		cancel(context.Canceled)
		err := <-result
		require.ErrorIs(t, err, context.Canceled)
		assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
		assert.Equal(t, 1, cl.pulls)
		assert.Zero(t, time.Since(start), "cancellation must not wait for the retry timer")
	})
}

func TestCanceledPullDoesNotContactDaemon(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(context.Canceled)
	cl := &failingPullClient{}
	require.ErrorIs(t, (&docker{client: cl}).pullImage(ctx, "example:latest", client.ImagePullOptions{}, io.Discard), context.Canceled)
	assert.Zero(t, cl.pulls)
}

type failingPullClient struct {
	client.APIClient
	pulls        int
	attemptTimes []time.Time
}

func (c *failingPullClient) ImagePull(context.Context, string, client.ImagePullOptions) (client.ImagePullResponse, error) {
	c.pulls++
	c.attemptTimes = append(c.attemptTimes, time.Now())
	return nil, io.ErrUnexpectedEOF
}
