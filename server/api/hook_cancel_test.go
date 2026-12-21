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
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/forge"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	store_types "codefloe.com/crowci/crow/v7/server/store/types"
)

const testCancelSecret = "0123456789abcdef"

func TestParseCancelTarget(t *testing.T) {
	t.Parallel()
	const host = "https://ci.example.com"

	for target, want := range map[string]cancelTarget{
		"https://ci.example.com/repos/3/pipeline/12":   {RepoID: 3, Number: 12},
		"https://ci.example.com/repos/3/pipeline/12/2": {RepoID: 3, Number: 12, WorkflowPID: 2},
	} {
		got, ok := parseCancelTarget(host, target)
		assert.True(t, ok, target)
		assert.Equal(t, want, got, target)
	}
	got, ok := parseCancelTarget(host+"/", "https://ci.example.com/repos/3/pipeline/12")
	assert.True(t, ok, "a host with a trailing slash")
	assert.Equal(t, cancelTarget{RepoID: 3, Number: 12}, got)

	for _, target := range []string{
		"",
		"https://other.example.com/repos/3/pipeline/12",
		"https://ci.example.com.evil.test/repos/3/pipeline/12",
		"https://ci.example.com/repos/3/pipeline",
		"https://ci.example.com/repos/3/pipelines/12",
		"https://ci.example.com/repos/x/pipeline/12",
		"https://ci.example.com/repos/3/pipeline/0",
		"https://ci.example.com/repos/3/pipeline/12/0",
		"https://ci.example.com/repos/3/pipeline/12/2/logs",
	} {
		_, ok := parseCancelTarget(host, target)
		assert.False(t, ok, target)
	}
}

func TestVerifyCancelHook(t *testing.T) {
	t.Parallel()
	body := []byte(`{"action":"cancel"}`)
	now := time.Unix(1700000000, 0)

	// The same vector Arbinel tests its signature with.
	assert.Equal(t, "bae8c5388ff6f50498252f937f7354ab2856829f719c6a922cd16e0b901af98f", signCancelHook(testCancelSecret, "1700000000", body))

	signature := "sha256=" + signCancelHook(testCancelSecret, "1700000000", body)
	assert.True(t, verifyCancelHook(testCancelSecret, "1700000000", signature, body, now))
	assert.True(t, verifyCancelHook(testCancelSecret, "1700000000", signature, body, now.Add(4*time.Minute)))
	assert.False(t, verifyCancelHook(testCancelSecret, "1700000000", signature, body, now.Add(6*time.Minute)), "too old")
	assert.False(t, verifyCancelHook(testCancelSecret, "1700000000", signature, body, now.Add(-6*time.Minute)), "from the future")
	assert.False(t, verifyCancelHook("another secret!!", "1700000000", signature, body, now))
	assert.False(t, verifyCancelHook(testCancelSecret, "1700000000", signature, []byte(`{"action":"other"}`), now))
	assert.False(t, verifyCancelHook(testCancelSecret, "1700000001", signature, body, now), "the timestamp is signed")
	assert.False(t, verifyCancelHook(testCancelSecret, "1700000000", signature[len("sha256="):], body, now), "the prefix is required")
	assert.False(t, verifyCancelHook(testCancelSecret, "soon", signature, body, now))
}

func TestCoversPipeline(t *testing.T) {
	t.Parallel()
	workflows := []*model.Workflow{
		{PID: 1, State: model.StatusRunning},
		{PID: 2, State: model.StatusPending},
		{PID: 3, State: model.StatusSuccess},
	}
	assert.True(t, coversPipeline([]int64{0}, workflows), "the pipeline as a whole")
	assert.True(t, coversPipeline([]int64{1, 2}, workflows), "every active workflow")
	assert.False(t, coversPipeline([]int64{1}, workflows))
	assert.False(t, coversPipeline([]int64{2, 3}, workflows))
}

type cancelHookFixture struct {
	store  *store_mocks.MockStore
	forge  *forge_mocks.MockForge
	queue  *queue_mocks.MockQueue
	repo   *model.Repo
	actor  *model.User
	owner  *model.User
	pl     *model.Pipeline
	secret string
}

// newCancelHookFixture sets up a repository with forge remote ID 63 whose
// pipeline 9 runs workflows 1 and 2. It must not run in parallel, since it
// swaps the server's services.
func newCancelHookFixture(t *testing.T) *cancelHookFixture {
	t.Helper()
	f := &cancelHookFixture{
		store:  new(store_mocks.MockStore),
		forge:  new(forge_mocks.MockForge),
		queue:  new(queue_mocks.MockQueue),
		repo:   &model.Repo{ID: 3, ForgeID: 1, ForgeRemoteID: "63", UserID: 5, FullName: "user2/app"},
		actor:  &model.User{ID: 7, Login: "user2"},
		owner:  &model.User{ID: 5, Login: "owner"},
		pl:     &model.Pipeline{ID: 90, RepoID: 3, Number: 9, Status: model.StatusRunning},
		secret: testCancelSecret,
	}

	host, services := server.Config.Server.Host, server.Config.Services
	t.Cleanup(func() {
		server.Config.Server.Host = host
		server.Config.Services = services
	})
	server.Config.Server.Host = "https://ci.example.com"
	server.Config.Services.Queue = f.queue
	server.Config.Services.Pubsub = pubsub.New()
	server.Config.Services.Manager = &mockManager{
		ForgeFromRepoFunc: func(_ *model.Repo) (forge.Forge, error) { return f.forge, nil },
	}

	f.store.On("GetRepo", int64(3)).Return(f.repo, nil).Maybe()
	f.store.On("ForgeGet", int64(1)).Return(&model.Forge{ID: 1, AdditionalOptions: model.JSONMapStringAny{model.ForgeOptionCancelSecret: testCancelSecret}}, nil).Maybe()
	return f
}

func (f *cancelHookFixture) post(t *testing.T, body string, sentAt time.Time) *httptest.ResponseRecorder {
	t.Helper()
	timestamp := strconv.FormatInt(sentAt.Unix(), 10)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/hook/cancel", bytes.NewBufferString(body))
	req.Header.Set(cancelHookTimestampHeader, timestamp)
	req.Header.Set(cancelHookSignatureHeader, "sha256="+signCancelHook(f.secret, timestamp, []byte(body)))
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Set("store", f.store)
	PostCancelHook(c)
	return w
}

func cancelHookBody(repoID int64, targets ...string) string {
	checks := ""
	for i, target := range targets {
		if i > 0 {
			checks += ","
		}
		checks += `{"context":"crow/` + strconv.Itoa(i) + `","target_url":"` + target + `"}`
	}
	return `{"action":"cancel","repository":{"id":` + strconv.FormatInt(repoID, 10) + `,"full_name":"user2/app"},` +
		`"sha":"abc","actor":{"id":2,"login":"user2"},"checks":[` + checks + `]}`
}

func TestPostCancelHook(t *testing.T) { //nolint:paralleltest // swaps the server's services
	gin.SetMode(gin.TestMode)

	t.Run("cancels one workflow as the user who asked", func(t *testing.T) {
		f := newCancelHookFixture(t)
		workflows := []*model.Workflow{
			{ID: 11, PID: 1, PipelineID: 90, State: model.StatusRunning, Children: []*model.Step{}},
			{ID: 12, PID: 2, PipelineID: 90, State: model.StatusRunning, Children: []*model.Step{}},
		}
		f.store.On("UserForgeGetByRemoteID", int64(1), model.ForgeRemoteID("2")).Return(&model.UserForge{UserID: 7, ForgeID: 1}, nil)
		f.store.On("GetUser", int64(7)).Return(f.actor, nil)
		f.store.On("UserForgeGet", int64(7), int64(1)).Return(&model.UserForge{UserID: 7, ForgeID: 1, AccessToken: "token"}, nil)
		f.store.On("GetPipelineNumber", f.repo, int64(9)).Return(f.pl, nil)
		f.store.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return(workflows, nil)
		f.store.On("WorkflowUpdate", mock.AnythingOfType("*model.Workflow")).Return(nil)
		f.queue.On("Error", mock.Anything, "11", mock.Anything).Return(nil)
		f.forge.On("Status", mock.Anything, f.actor, f.repo, f.pl,
			mock.MatchedBy(func(w *model.Workflow) bool { return w.ID == 11 })).Return(nil)

		w := f.post(t, cancelHookBody(63, "https://ci.example.com/repos/3/pipeline/9/1"), time.Now())

		assert.Equal(t, http.StatusAccepted, w.Code, w.Body.String())
		assert.JSONEq(t, `{"canceled":1,"skipped":0}`, w.Body.String())
		assert.Equal(t, "token", f.actor.AccessToken, "cancels with the actor's token")
		f.queue.AssertExpectations(t)
		f.forge.AssertExpectations(t)
	})

	t.Run("falls back to the owner, and skips what has ended", func(t *testing.T) {
		f := newCancelHookFixture(t)
		f.store.On("UserForgeGetByRemoteID", int64(1), model.ForgeRemoteID("2")).Return(nil, store_types.RecordNotExist)
		f.store.On("GetUser", int64(5)).Return(f.owner, nil)
		f.store.On("UserForgeGet", int64(5), int64(1)).Return(nil, store_types.RecordNotExist)
		f.store.On("GetPipelineNumber", f.repo, int64(9)).Return(&model.Pipeline{ID: 90, Number: 9, Status: model.StatusSuccess}, nil)
		f.store.On("WorkflowGetTree", mock.AnythingOfType("*model.Pipeline")).Return([]*model.Workflow{{ID: 11, PID: 1, State: model.StatusSuccess}}, nil)
		f.store.On("GetPipelineNumber", f.repo, int64(10)).Return(nil, store_types.RecordNotExist)

		w := f.post(t, cancelHookBody(63, "https://ci.example.com/repos/3/pipeline/9/1", "https://ci.example.com/repos/3/pipeline/10"), time.Now())

		assert.Equal(t, http.StatusAccepted, w.Code, w.Body.String())
		assert.JSONEq(t, `{"canceled":0,"skipped":2}`, w.Body.String())
		f.store.AssertCalled(t, "GetUser", int64(5))
	})

	t.Run("refuses a bad signature", func(t *testing.T) {
		f := newCancelHookFixture(t)
		f.secret = "a different secret"
		w := f.post(t, cancelHookBody(63, "https://ci.example.com/repos/3/pipeline/9/1"), time.Now())
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		f.store.AssertNotCalled(t, "GetPipelineNumber", mock.Anything, mock.Anything)
	})

	t.Run("refuses an old request", func(t *testing.T) {
		f := newCancelHookFixture(t)
		w := f.post(t, cancelHookBody(63, "https://ci.example.com/repos/3/pipeline/9/1"), time.Now().Add(-time.Hour))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("refuses checks of another repository", func(t *testing.T) {
		f := newCancelHookFixture(t)
		w := f.post(t, cancelHookBody(64, "https://ci.example.com/repos/3/pipeline/9/1"), time.Now())
		assert.Equal(t, http.StatusForbidden, w.Code)
		f.store.AssertNotCalled(t, "GetPipelineNumber", mock.Anything, mock.Anything)
	})

	t.Run("refuses checks of several repositories", func(t *testing.T) {
		f := newCancelHookFixture(t)
		w := f.post(t, cancelHookBody(63, "https://ci.example.com/repos/3/pipeline/9/1", "https://ci.example.com/repos/4/pipeline/1"), time.Now())
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("refuses targets that are not Crow pipelines", func(t *testing.T) {
		f := newCancelHookFixture(t)
		w := f.post(t, cancelHookBody(63, "https://elsewhere.example.com/repos/3/pipeline/9/1"), time.Now())
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("is off for a forge without a cancel secret", func(t *testing.T) {
		f := newCancelHookFixture(t)
		f.store = new(store_mocks.MockStore)
		f.store.On("GetRepo", int64(3)).Return(f.repo, nil)
		f.store.On("ForgeGet", int64(1)).Return(&model.Forge{ID: 1}, nil)
		w := f.post(t, cancelHookBody(63, "https://ci.example.com/repos/3/pipeline/9/1"), time.Now())
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}
