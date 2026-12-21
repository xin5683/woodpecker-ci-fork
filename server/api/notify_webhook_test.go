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
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/notifywebhook"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
)

type notifyWebhookFixture struct {
	store store.Store
	repo  *model.Repo
	org   *model.Org
	hits  *atomic.Int32
	url   string
}

func newNotifyWebhookFixture(t *testing.T) *notifyWebhookFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	s, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	require.NoError(t, s.Migrate(context.Background(), false))
	t.Cleanup(func() { _ = s.Close() })

	org := &model.Org{Name: "org", ForgeID: 1}
	require.NoError(t, s.OrgCreate(org))
	repo := &model.Repo{ForgeID: 1, ForgeRemoteID: "1", OrgID: org.ID, Owner: "org", Name: "repo", FullName: "org/repo"}
	require.NoError(t, s.CreateRepo(repo))

	hits := new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	old := server.Config.Services.NotifyWebhooks
	t.Cleanup(func() { server.Config.Services.NotifyWebhooks = old })
	server.Config.Services.NotifyWebhooks = notifywebhook.New(notifywebhook.Config{
		AllowedHosts: []string{"127.0.0.1"}, RetryWait: time.Millisecond, Attempts: 1,
	})

	return &notifyWebhookFixture{store: s, repo: repo, org: org, hits: hits, url: srv.URL + "/hook-token"}
}

func (f *notifyWebhookFixture) repoCtx() context.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Set("store", f.store)
	c.Set("repo", f.repo)
	return testCtx(c)
}

func (f *notifyWebhookFixture) orgCtx() context.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Set("store", f.store)
	c.Set("org", f.org)
	return testCtx(c)
}

func TestRepoNotifyWebhookLifecycle(t *testing.T) {
	f := newNotifyWebhookFixture(t)
	ctx := f.repoCtx()

	created, err := PostRepoNotifyWebhook(ctx, &PostRepoNotifyWebhookInput{Body: NotifyWebhookBody{
		Name: "chat", URL: f.url, Secret: "s", Format: model.NotifyWebhookFormatCrow,
		Events: []model.NotificationEvent{model.NotificationEventFailure}, TriggerEvents: []model.WebhookEvent{model.EventPush, model.EventPull}, Target: "main",
	}})
	require.NoError(t, err)
	w := created.Body
	assert.Empty(t, w.URL, "the URL is never returned")
	assert.Empty(t, w.Secret)
	assert.True(t, w.HasSecret)
	assert.Equal(t, "127.0.0.1", w.Host[:9])
	assert.True(t, w.Enabled)
	assert.Equal(t, f.repo.ID, w.RepoID)

	stored, err := f.store.NotifyWebhookGet(w.ID)
	require.NoError(t, err)
	assert.Equal(t, f.url, stored.URL)

	list, err := GetRepoNotifyWebhooks(ctx, &RepoNotifyWebhookListInput{})
	require.NoError(t, err)
	require.Len(t, list.Body, 1)
	assert.Empty(t, list.Body[0].URL)

	// the org does not own the repo's webhook
	_, err = GetOrgNotifyWebhook(f.orgCtx(), &OrgNotifyWebhookInput{WebhookID: w.ID})
	assert.Equal(t, http.StatusNotFound, statusOf(t, err))
	_, err = DeleteOrgNotifyWebhook(f.orgCtx(), &OrgNotifyWebhookInput{WebhookID: w.ID})
	assert.Equal(t, http.StatusNotFound, statusOf(t, err))

	tested, err := PostRepoNotifyWebhookTest(ctx, &RepoNotifyWebhookInput{WebhookID: w.ID})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, tested.Body.Status)
	assert.Empty(t, tested.Body.Error)
	assert.Equal(t, int32(1), f.hits.Load())
	stored, err = f.store.NotifyWebhookGet(w.ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, stored.LastStatus)
	assert.NotZero(t, stored.LastDelivery)

	empty, disabled, newURL := "", false, f.url+"2"
	patched, err := PatchRepoNotifyWebhook(ctx, &PatchRepoNotifyWebhookInput{WebhookID: w.ID, Body: NotifyWebhookPatchBody{
		Secret: &empty, Enabled: &disabled, URL: &newURL,
	}})
	require.NoError(t, err)
	assert.False(t, patched.Body.HasSecret)
	assert.False(t, patched.Body.Enabled)
	assert.Zero(t, patched.Body.LastStatus, "a new URL resets the delivery status")
	assert.Equal(t, "main", patched.Body.Target, "omitted fields are kept")
	assert.Equal(t, model.JSONSliceWebhookEvent{model.EventPush, model.EventPull}, patched.Body.TriggerEvents, "omitted triggers are kept")

	all := []model.WebhookEvent{}
	cleared, err := PatchRepoNotifyWebhook(ctx, &PatchRepoNotifyWebhookInput{WebhookID: w.ID, Body: NotifyWebhookPatchBody{
		TriggerEvents: &all, Target: &empty,
	}})
	require.NoError(t, err)
	assert.Empty(t, cleared.Body.TriggerEvents, "an empty list covers all events")
	stored, err = f.store.NotifyWebhookGet(w.ID)
	require.NoError(t, err)
	assert.Equal(t, newURL, stored.URL)

	_, err = DeleteRepoNotifyWebhook(ctx, &RepoNotifyWebhookInput{WebhookID: w.ID})
	require.NoError(t, err)
	_, err = GetRepoNotifyWebhook(ctx, &RepoNotifyWebhookInput{WebhookID: w.ID})
	assert.Equal(t, http.StatusNotFound, statusOf(t, err))
}

func TestNotifyWebhookRejectsInvalidSettings(t *testing.T) {
	f := newNotifyWebhookFixture(t)
	ctx := f.orgCtx()
	valid := func() NotifyWebhookBody {
		return NotifyWebhookBody{
			Name: "chat", URL: "https://8.8.8.8/hook", Format: model.NotifyWebhookFormatSlack,
			Events: []model.NotificationEvent{model.NotificationEventStatusChange},
		}
	}

	for name, change := range map[string]func(*NotifyWebhookBody){
		"private address":             func(b *NotifyWebhookBody) { b.URL = "http://169.254.169.254/latest/meta-data" },
		"no events":                   func(b *NotifyWebhookBody) { b.Events = nil },
		"pull request status changes": func(b *NotifyWebhookBody) { b.TriggerEvents = []model.WebhookEvent{model.EventPull} },
		"tag target":                  func(b *NotifyWebhookBody) { b.TriggerEvents, b.Target = []model.WebhookEvent{model.EventTag}, "v1" },
	} {
		t.Run(name, func(t *testing.T) {
			body := valid()
			change(&body)
			_, err := PostOrgNotifyWebhook(ctx, &PostOrgNotifyWebhookInput{Body: body})
			assert.Equal(t, http.StatusUnprocessableEntity, statusOf(t, err))
		})
	}

	created, err := PostOrgNotifyWebhook(ctx, &PostOrgNotifyWebhookInput{Body: valid()})
	require.NoError(t, err)
	assert.Equal(t, f.org.ID, created.Body.OrgID)
	assert.Zero(t, created.Body.RepoID)

	private := "http://10.0.0.1/hook"
	_, err = PatchOrgNotifyWebhook(ctx, &PatchOrgNotifyWebhookInput{WebhookID: created.Body.ID, Body: NotifyWebhookPatchBody{URL: &private}})
	assert.Equal(t, http.StatusUnprocessableEntity, statusOf(t, err))

	list, err := GetOrgNotifyWebhooks(ctx, &OrgNotifyWebhookListInput{})
	require.NoError(t, err)
	assert.Len(t, list.Body, 1)

	// the org's webhook covers the repo, but the repo lists only its own
	forRepo, err := f.store.NotifyWebhookListForRepo(f.repo)
	require.NoError(t, err)
	assert.Len(t, forRepo, 1)
	repoList, err := GetRepoNotifyWebhooks(f.repoCtx(), &RepoNotifyWebhookListInput{})
	require.NoError(t, err)
	assert.Empty(t, repoList.Body)
}
