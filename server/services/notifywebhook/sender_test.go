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

package notifywebhook

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
)

var (
	testRepo     = &model.Repo{ID: 7, FullName: "owner/repo", ForgeURL: "https://forge/owner/repo"}
	testPipeline = &model.Pipeline{
		Number: 12, Status: model.StatusFailure, Event: model.EventPush, Branch: "main",
		Commit: "0123456789abcdef", Message: "fix <!channel> @everyone\nbody", Author: "alice",
	}
)

func testMessage(label string) *Message {
	return &Message{Repo: testRepo, Pipeline: testPipeline, Label: label}
}

// localSender allows the loopback address of httptest servers.
func localSender(t *testing.T) *Sender {
	t.Helper()
	return New(Config{ServerHost: "https://ci.example.com/", AllowedHosts: []string{"127.0.0.1"}, RetryWait: time.Millisecond})
}

type received struct {
	header http.Header
	body   []byte
}

func receiver(t *testing.T, statuses ...int) (*httptest.Server, *[]received) {
	t.Helper()
	var got []received
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, received{header: r.Header.Clone(), body: body})
		status := http.StatusNoContent
		if n := int(calls.Add(1)) - 1; n < len(statuses) {
			status = statuses[n]
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte("nope"))
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestSendCrowSigned(t *testing.T) {
	srv, got := receiver(t)
	hook := &model.NotifyWebhook{URL: srv.URL, Format: model.NotifyWebhookFormatCrow, Secret: "s3cret"}
	status, err := localSender(t).Send(t.Context(), hook, testMessage(LabelBroken))
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, status)
	require.Len(t, *got, 1)

	r := (*got)[0]
	assert.Equal(t, "application/json", r.header.Get("Content-Type"))
	assert.Equal(t, "pipeline", r.header.Get(EventHeader))
	assert.Equal(t, Sign("s3cret", r.header.Get(TimestampHeader), r.body), r.header.Get(SignatureHeader))

	var payload CrowPayload
	require.NoError(t, json.Unmarshal(r.body, &payload))
	assert.Equal(t, PayloadVersion, payload.Version)
	assert.Equal(t, "broken", payload.Label)
	assert.Equal(t, "owner/repo: pipeline #12 on main is broken", payload.Summary)
	assert.Equal(t, "https://ci.example.com/repos/7/pipeline/12", payload.Pipeline.URL)
	assert.Equal(t, "failure", payload.Pipeline.Status)
}

func TestSendCrowUnsigned(t *testing.T) {
	srv, got := receiver(t)
	hook := &model.NotifyWebhook{URL: srv.URL, Format: model.NotifyWebhookFormatCrow}
	_, err := localSender(t).Send(t.Context(), hook, testMessage(LabelTest))
	require.NoError(t, err)
	assert.Empty(t, (*got)[0].header.Get(SignatureHeader))
	assert.Equal(t, "test", (*got)[0].header.Get(EventHeader))
}

func TestRenderDiscord(t *testing.T) {
	req, err := render(model.NotifyWebhookFormatDiscord, &Message{Repo: testRepo, Pipeline: testPipeline, Label: "failure", Link: "https://ci/x"})
	require.NoError(t, err)
	var payload discordPayload
	require.NoError(t, json.Unmarshal(req.body, &payload))
	require.Len(t, payload.Embeds, 1)
	assert.Equal(t, "owner/repo: pipeline #12 on main failed", payload.Embeds[0].Title)
	assert.Equal(t, "https://ci/x", payload.Embeds[0].URL)
	assert.Equal(t, "fix <!channel> @everyone", payload.Embeds[0].Description)
	assert.Equal(t, colorFailure, payload.Embeds[0].Color)
	assert.Contains(t, string(req.body), `"allowed_mentions":{}`, "a commit message cannot ping anybody")
}

func TestRenderSlackEscapes(t *testing.T) {
	req, err := render(model.NotifyWebhookFormatSlack, &Message{Repo: testRepo, Pipeline: testPipeline, Label: LabelFixed, Link: "https://ci/x"})
	require.NoError(t, err)
	var payload slackPayload
	require.NoError(t, json.Unmarshal(req.body, &payload))
	assert.Equal(t, "<https://ci/x|owner/repo: pipeline #12 on main is fixed>\nfix &lt;!channel&gt; @everyone\ncommit 01234567 by alice", payload.Text)
	assert.Equal(t, payload.Text, payload.Blocks[0].Text.Text)
}

func TestRenderNtfy(t *testing.T) {
	p := *testPipeline
	p.Event, p.Sender = model.EventCron, "nightly – ü"
	req, err := render(model.NotifyWebhookFormatNtfy, &Message{Repo: testRepo, Pipeline: &p, Label: "error", Link: "https://ci/x"})
	require.NoError(t, err)
	assert.Equal(t, "fix <!channel> @everyone\ncommit 01234567 by alice", string(req.body))
	assert.Equal(t, "https://ci/x", req.headers.Get("Click"))
	assert.Equal(t, "high", req.headers.Get("Priority"))
	assert.Equal(t, "x", req.headers.Get("Tags"))
	assert.True(t, strings.HasPrefix(req.headers.Get("Title"), "=?utf-8?q?"), "a non-ASCII title is encoded")
}

func TestRenderGotify(t *testing.T) {
	p := *testPipeline
	p.Status, p.Event, p.DeployTo = model.StatusSuccess, model.EventDeploy, "production"
	req, err := render(model.NotifyWebhookFormatGotify, &Message{Repo: testRepo, Pipeline: &p, Label: "success", Link: "https://ci/x"})
	require.NoError(t, err)
	var payload gotifyPayload
	require.NoError(t, json.Unmarshal(req.body, &payload))
	assert.Equal(t, "owner/repo: pipeline #12 deploying to production succeeded", payload.Title)
	assert.Equal(t, gotifyPriority, payload.Priority)
	assert.True(t, strings.HasSuffix(payload.Message, "\nhttps://ci/x"))
}

func TestSendRetriesTemporaryFailures(t *testing.T) {
	srv, got := receiver(t, http.StatusBadGateway, http.StatusTooManyRequests)
	hook := &model.NotifyWebhook{URL: srv.URL, Format: model.NotifyWebhookFormatSlack}
	status, err := localSender(t).Send(t.Context(), hook, testMessage("failure"))
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, status)
	assert.Len(t, *got, 3)
}

func TestSendDoesNotRetryClientErrors(t *testing.T) {
	srv, got := receiver(t, http.StatusNotFound)
	hook := &model.NotifyWebhook{URL: srv.URL + "/token", Format: model.NotifyWebhookFormatDiscord}
	status, err := localSender(t).Send(t.Context(), hook, testMessage("failure"))
	require.Error(t, err)
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "the webhook answered 404 Not Found: nope", err.Error())
	assert.Len(t, *got, 1)
}

func TestSendDoesNotFollowRedirects(t *testing.T) {
	srv, got := receiver(t, http.StatusFound)
	hook := &model.NotifyWebhook{URL: srv.URL, Format: model.NotifyWebhookFormatCrow}
	status, err := localSender(t).Send(t.Context(), hook, testMessage("failure"))
	require.Error(t, err)
	assert.Equal(t, http.StatusFound, status)
	assert.Len(t, *got, 1)
}

func TestSendRefusesPrivateAddresses(t *testing.T) {
	srv, got := receiver(t)
	hook := &model.NotifyWebhook{URL: srv.URL + "/secret-token", Format: model.NotifyWebhookFormatCrow}
	sender := New(Config{RetryWait: time.Millisecond})
	status, err := sender.Send(t.Context(), hook, testMessage("failure"))
	require.ErrorIs(t, err, ErrNotAllowed)
	assert.Zero(t, status)
	assert.Empty(t, *got, "the request never reaches the internal address")
	assert.NotContains(t, err.Error(), "secret-token")
}

func TestSendErrorHidesURL(t *testing.T) {
	// nothing listens on port 1
	hook := &model.NotifyWebhook{URL: "http://127.0.0.1:1/secret-token", Format: model.NotifyWebhookFormatCrow}
	sender := New(Config{AllowedHosts: []string{"127.0.0.1"}, Attempts: 1})
	_, err := sender.Send(t.Context(), hook, testMessage("failure"))
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret-token")
}

func TestCheckURL(t *testing.T) {
	sender := New(Config{AllowedHosts: []string{"Internal.Example"}})
	sender.lookupHost = func(_ context.Context, host string) ([]string, error) {
		switch host {
		case "public.example":
			return []string{"8.8.8.8"}, nil
		case "mixed.example":
			return []string{"8.8.8.8", "10.0.0.1"}, nil
		default:
			return nil, &url.Error{Op: "lookup", URL: host, Err: io.EOF}
		}
	}
	ctx := t.Context()
	assert.NoError(t, sender.CheckURL(ctx, "https://public.example/hook"))
	assert.NoError(t, sender.CheckURL(ctx, "https://8.8.8.8/hook"))
	assert.NoError(t, sender.CheckURL(ctx, "http://internal.example:8080/hook"), "allowed hosts skip the check")
	assert.ErrorIs(t, sender.CheckURL(ctx, "https://mixed.example/hook"), ErrNotAllowed)
	assert.ErrorIs(t, sender.CheckURL(ctx, "http://169.254.169.254/latest"), ErrNotAllowed)
	assert.ErrorIs(t, sender.CheckURL(ctx, "http://[::1]/"), ErrNotAllowed)
	assert.ErrorIs(t, sender.CheckURL(ctx, "ftp://public.example/"), model.ErrNotifyWebhookURL)
	assert.ErrorIs(t, sender.CheckURL(ctx, "https://user:pw@public.example/"), model.ErrNotifyWebhookURL)
	assert.Error(t, sender.CheckURL(ctx, "https://unknown.example/"))
}

func TestRenderPullRequest(t *testing.T) {
	p := *testPipeline
	p.Event, p.Ref, p.Title, p.Message = model.EventPull, "refs/pull/34/head", "Update dependency x", "chore: bump x\n\nbody"
	req, err := render(model.NotifyWebhookFormatCrow, &Message{Repo: testRepo, Pipeline: &p, Label: "failure", Link: "https://ci/x"})
	require.NoError(t, err)
	var payload CrowPayload
	require.NoError(t, json.Unmarshal(req.body, &payload))
	assert.Equal(t, "owner/repo: pipeline #12 for PR #34 into main failed", payload.Summary)
	assert.Equal(t, int64(34), payload.Pipeline.PullRequest)
	assert.Equal(t, "Update dependency x", payload.Pipeline.Title)

	req, err = render(model.NotifyWebhookFormatDiscord, &Message{Repo: testRepo, Pipeline: &p, Label: "failure", Link: "https://ci/x"})
	require.NoError(t, err)
	var discord discordPayload
	require.NoError(t, json.Unmarshal(req.body, &discord))
	assert.Equal(t, "Update dependency x", discord.Embeds[0].Description, "the title of the pull request leads")

	p.Ref = "refs/heads/feature"
	assert.Equal(t, "for a pull request into main", targetLabel(&p))
	assert.Zero(t, pullRequestNumber(testPipeline), "a push has no pull request")
}

func TestPipelineLinkAppLink(t *testing.T) {
	repo := &model.Repo{ID: 7}
	pipeline := &model.Pipeline{Number: 3}

	plain := New(Config{ServerHost: "https://ci.example.com/"})
	assert.Equal(t, "https://ci.example.com/repos/7/pipeline/3", plain.PipelineLink(repo, pipeline))

	wrapped := New(Config{ServerHost: "https://ci.example.com/", AppLinkBase: "https://crowci.com/o/"})
	assert.Equal(t, "https://crowci.com/o/#u=https%3A%2F%2Fci.example.com%2Frepos%2F7%2Fpipeline%2F3", wrapped.PipelineLink(repo, pipeline))
}
