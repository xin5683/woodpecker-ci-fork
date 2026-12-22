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
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/logging"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

// capturePublisher hands the stream's receiver to the test, so the test can
// deliver messages synchronously and in order.
type capturePublisher struct {
	receivers chan pubsub.Receiver
}

func (p *capturePublisher) Publish(pubsub.Message) {}

func (p *capturePublisher) Subscribe(ctx context.Context, receiver pubsub.Receiver) {
	p.receivers <- receiver
	<-ctx.Done()
}

// streamedRepos opens /stream/events as user (nil for anonymous), delivers one
// event per repo and returns the repos whose events reached the client.
func streamedRepos(t *testing.T, user *model.User, permitted []*model.Repo, repos []*model.Repo) []string {
	t.Helper()
	gin.SetMode(gin.TestMode)

	publisher := &capturePublisher{receivers: make(chan pubsub.Receiver, 1)}
	previous := server.Config.Services.Pubsub
	server.Config.Services.Pubsub = publisher
	t.Cleanup(func() { server.Config.Services.Pubsub = previous })

	_store := store_mocks.NewMockStore(t)
	if user != nil {
		_store.On("RepoList", user, false, true).Return(permitted, nil)
	}

	router := gin.New()
	router.GET("/stream/events", func(c *gin.Context) {
		c.Set("store", _store)
		if user != nil {
			c.Set("user", user)
		}
		EventStreamSSE(c)
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/stream/events", nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	var receive pubsub.Receiver
	select {
	case receive = <-publisher.receivers:
	case <-ctx.Done():
		t.Fatal("stream never subscribed")
	}

	// A trailing public event marks the end of the delivered events.
	end := &model.Repo{FullName: "end/marker", Visibility: model.VisibilityPublic}
	for _, repo := range append(repos, end) {
		receive(pubsub.Message{Labels: pubsub.RepoLabels(repo), Data: []byte(repo.FullName)})
	}

	var got []string
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		data, ok := strings.CutPrefix(scanner.Text(), "data: ")
		if !ok {
			continue
		}
		if data == end.FullName {
			return got
		}
		got = append(got, data)
	}
	t.Fatalf("stream ended before the end marker: %v", scanner.Err())
	return nil
}

func TestEventStreamSSEHonorsCrowVisibility(t *testing.T) {
	// All three repos are public on the forge; only their Crow visibility differs.
	public := &model.Repo{FullName: "octo/public", Visibility: model.VisibilityPublic}
	internal := &model.Repo{FullName: "octo/internal", Visibility: model.VisibilityInternal}
	private := &model.Repo{FullName: "octo/private", Visibility: model.VisibilityPrivate}
	repos := []*model.Repo{public, internal, private}

	t.Run("anonymous", func(t *testing.T) {
		got := streamedRepos(t, nil, nil, repos)
		assert.Equal(t, []string{"octo/public"}, got)
	})

	t.Run("logged in without repo permission", func(t *testing.T) {
		got := streamedRepos(t, &model.User{ID: 1}, nil, repos)
		assert.Equal(t, []string{"octo/public", "octo/internal"}, got)
	})

	t.Run("logged in with repo permission", func(t *testing.T) {
		got := streamedRepos(t, &model.User{ID: 2}, []*model.Repo{internal, private}, repos)
		assert.Equal(t, []string{"octo/public", "octo/internal", "octo/private"}, got)
	})
}

// scriptedLog hands each Tail the batches it holds, then ends the tail.
type scriptedLog struct {
	batches [][]*model.LogEntry
}

func (l *scriptedLog) Open(context.Context, int64) error { return nil }

func (l *scriptedLog) Write(context.Context, int64, []*model.LogEntry) error { return nil }

func (l *scriptedLog) Tail(ctx context.Context, _ int64, handler logging.LogChan) error {
	for _, batch := range l.batches {
		select {
		case handler <- batch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (l *scriptedLog) Close(context.Context, int64) error { return nil }

// streamLogLines opens the log stream of step and returns the lines it sends
// until the server ends it.
func streamLogLines(t *testing.T, step *model.Step, logs logging.Log) []string {
	t.Helper()
	gin.SetMode(gin.TestMode)

	previous := server.Config.Services.Logs
	server.Config.Services.Logs = logs
	t.Cleanup(func() { server.Config.Services.Logs = previous })

	repo := &model.Repo{ID: 1, FullName: "octo/repo"}
	pipeline := &model.Pipeline{ID: step.PipelineID, Number: 3}
	_store := store_mocks.NewMockStore(t)
	_store.EXPECT().GetPipelineNumber(repo, int64(3)).Return(pipeline, nil)
	_store.EXPECT().StepLoad(step.ID).Return(step, nil)

	router := gin.New()
	router.GET("/stream/logs/:repo_id/:pipeline/:stepId", func(c *gin.Context) {
		c.Set("store", _store)
		c.Set("repo", repo)
		LogStreamSSE(c)
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/stream/logs/1/3/%d", srv.URL, step.ID), nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	var lines []string
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		if line := scanner.Text(); line != "" && !strings.HasPrefix(line, ":") {
			lines = append(lines, line)
		}
	}
	require.NoError(t, scanner.Err())
	return lines
}

// The handler alone writes the stream, so log lines, reload signals and the
// end of the stream arrive whole and in the order the logger sent them.
func TestLogStreamSSESendsSignalsInOrder(t *testing.T) {
	step := &model.Step{ID: 9, PipelineID: 2, State: model.StatusRunning}
	reload := &model.LogEntry{ID: -1, Line: -1, Type: model.LogEntryMetadata, Data: []byte(`{"reload":true}`)}
	logs := &scriptedLog{batches: [][]*model.LogEntry{
		{{ID: 1, StepID: 9, Line: 0, Data: []byte("first")}},
		{reload},
		{{ID: 2, StepID: 9, Line: 1, Data: []byte("second")}},
	}}

	lines := streamLogLines(t, step, logs)

	require.Len(t, lines, 8)
	assert.Equal(t, "id: 1", lines[0])
	assert.Contains(t, lines[1], `"line":0`)
	assert.Equal(t, "event: reload", lines[2])
	assert.Equal(t, `data: {"reload":true}`, lines[3])
	assert.Equal(t, "id: 2", lines[4])
	assert.Contains(t, lines[5], `"line":1`)
	assert.Equal(t, []string{"event: error", "data: eof"}, lines[6:])
}

// A client that reconnects after the step ended gets the end of the stream
// right away instead of a stream that never closes.
func TestLogStreamSSEEndsForFinishedStep(t *testing.T) {
	step := &model.Step{ID: 9, PipelineID: 2, State: model.StatusSuccess}

	lines := streamLogLines(t, step, &blockingLog{})

	assert.Equal(t, []string{"event: error", "data: eof"}, lines)
}

// blockingLog tails until the client leaves, like a stream nobody closes.
type blockingLog struct{ scriptedLog }

func (l *blockingLog) Tail(ctx context.Context, _ int64, _ logging.LogChan) error {
	<-ctx.Done()
	return ctx.Err()
}
