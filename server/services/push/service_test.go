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
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// fakeStore holds users, their repo permissions, forge logins and devices.
type fakeStore struct {
	store.Store
	mu        sync.Mutex
	users     map[int64]*model.User
	perms     map[int64]*model.Perm // user id -> permission on the repo
	logins    map[int64]string      // user id -> forge login
	devices   []*model.PushDevice
	pipelines map[int64]*model.Pipeline
	repos     map[int64]*model.Repo
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users: map[int64]*model.User{}, perms: map[int64]*model.Perm{}, logins: map[int64]string{},
		pipelines: map[int64]*model.Pipeline{}, repos: map[int64]*model.Repo{},
	}
}

func (f *fakeStore) addUser(u *model.User, perm *model.Perm, login string, tokens ...string) {
	f.users[u.ID] = u
	if perm != nil {
		f.perms[u.ID] = perm
	}
	if login != "" {
		f.logins[u.ID] = login
	}
	for _, tok := range tokens {
		f.devices = append(f.devices, &model.PushDevice{ID: int64(len(f.devices) + 1), UserID: u.ID, Token: tok, Platform: model.PushPlatformIOS})
	}
}

func (f *fakeStore) GetUser(id int64) (*model.User, error) {
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return nil, types.RecordNotExist
}

func (f *fakeStore) PermFind(u *model.User, _ *model.Repo) (*model.Perm, error) {
	if p, ok := f.perms[u.ID]; ok {
		return p, nil
	}
	return nil, types.RecordNotExist
}

func (f *fakeStore) UserForgeGet(userID, _ int64) (*model.UserForge, error) {
	if login, ok := f.logins[userID]; ok {
		return &model.UserForge{UserID: userID, ForgeLogin: login}, nil
	}
	return nil, types.RecordNotExist
}

func (f *fakeStore) GetPipeline(id int64) (*model.Pipeline, error) {
	if p, ok := f.pipelines[id]; ok {
		return p, nil
	}
	return nil, types.RecordNotExist
}

func (f *fakeStore) GetRepo(id int64) (*model.Repo, error) {
	if r, ok := f.repos[id]; ok {
		return r, nil
	}
	return nil, types.RecordNotExist
}

func (f *fakeStore) PushDeviceUserIDs() ([]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []int64
	for _, d := range f.devices {
		if !slices.Contains(ids, d.UserID) {
			ids = append(ids, d.UserID)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func (f *fakeStore) PushDeviceListByUser(id int64) ([]*model.PushDevice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*model.PushDevice
	for _, d := range f.devices {
		if d.UserID == id {
			out = append(out, d)
		}
	}
	return out, nil
}

func (f *fakeStore) PushDeviceDeleteToken(token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.devices = slices.DeleteFunc(f.devices, func(d *model.PushDevice) bool { return d.Token == token })
	return nil
}

func (f *fakeStore) tokens() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, d := range f.devices {
		out = append(out, d.Token)
	}
	return out
}

// fakeRelay records the payloads it receives and answers 410 for gone tokens.
type fakeRelay struct {
	mu       sync.Mutex
	payloads []Payload
	gone     map[string]bool
}

func (r *fakeRelay) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var p Payload
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&p))
		r.mu.Lock()
		r.payloads = append(r.payloads, p)
		gone := r.gone[p.DeviceToken]
		r.mu.Unlock()
		if gone {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (r *fakeRelay) received() []Payload {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.payloads)
}

var testRepo = &model.Repo{ID: 51, ForgeID: 1, FullName: "northwind/website", Visibility: model.VisibilityPrivate}

// approvalUsers sets up users with every kind of access to testRepo.
func approvalUsers() *fakeStore {
	f := newFakeStore()
	f.addUser(&model.User{ID: 1, Admin: true}, nil, "", "admin-phone")
	f.addUser(&model.User{ID: 2}, &model.Perm{Pull: true, Push: true}, "pusher", "pusher-phone")
	f.addUser(&model.User{ID: 3}, &model.Perm{Pull: true}, "reader", "reader-phone")
	f.addUser(&model.User{ID: 4}, &model.Perm{Pull: true, Push: true, Admin: true}, "maintainer", "maintainer-phone")
	f.addUser(&model.User{ID: 5}, nil, "stranger", "stranger-phone")
	// a user with push access but no device is never a recipient
	f.addUser(&model.User{ID: 6}, &model.Perm{Pull: true, Push: true}, "no-device")
	return f
}

func TestApproversWithoutApproverList(t *testing.T) {
	f := approvalUsers()
	svc := New(t.Context(), f, Config{RelayURL: "http://relay.invalid"})
	defer svc.Close()
	// like the pending approvals list: admins and users with push or admin permission
	assert.Equal(t, []int64{1, 2, 4}, svc.Approvers(t.Context(), testRepo, &model.Workflow{}))
}

func TestApproversWithApproverList(t *testing.T) {
	f := approvalUsers()
	svc := New(t.Context(), f, Config{RelayURL: "http://relay.invalid"})
	defer svc.Close()
	// a named approver needs no push permission, and admins are not added
	assert.Equal(t, []int64{3}, svc.Approvers(t.Context(), testRepo, &model.Workflow{ApprovalUsers: []string{"reader"}}))
}

func TestWorkflowApprovalWaitingSendsToApprovers(t *testing.T) {
	f := approvalUsers()
	f.repos[testRepo.ID] = testRepo
	f.pipelines[9] = &model.Pipeline{ID: 9, RepoID: testRepo.ID, Number: 813, Event: model.EventPush, Branch: "main"}
	relay := &fakeRelay{gone: map[string]bool{"pusher-phone": true}}
	svc := New(t.Context(), f, Config{RelayURL: relay.start(t), ServerHost: "https://ci.example.com/"})

	svc.WorkflowApprovalWaiting(&model.Workflow{ID: 3, PipelineID: 9, Name: "deploy-production"})
	svc.Close()

	got := relay.received()
	require.Len(t, got, 3)
	var tokens []string
	for _, p := range got {
		tokens = append(tokens, p.DeviceToken)
		assert.Equal(t, KindApproval, p.Kind)
		assert.Equal(t, model.PushPlatformIOS, p.Platform)
		assert.Equal(t, "Approval needed: deploy-production", p.Title)
		assert.Equal(t, "northwind/website, pipeline #813", p.Body)
		assert.Equal(t, "https://ci.example.com/repos/51/pipeline/813", p.URL)
		assert.Len(t, p.CollapseID, 64)
		assert.Equal(t, got[0].CollapseID, p.CollapseID)
	}
	assert.ElementsMatch(t, []string{"admin-phone", "pusher-phone", "maintainer-phone"}, tokens)
	// the relay answered 410 for one device, which is deleted
	assert.NotContains(t, f.tokens(), "pusher-phone")
	assert.Contains(t, f.tokens(), "admin-phone")
}

func TestPipelineApprovalWaitingSendsToPushers(t *testing.T) {
	f := approvalUsers()
	relay := &fakeRelay{}
	svc := New(t.Context(), f, Config{RelayURL: relay.start(t), ServerHost: "https://ci.example.com"})

	svc.PipelineApprovalWaiting(testRepo, &model.Pipeline{ID: 9, Number: 12, Event: model.EventPull, Title: "Fix typo\n\nlong text"})
	svc.Close()

	got := relay.received()
	require.Len(t, got, 3)
	assert.Equal(t, "Approval needed: Fix typo", got[0].Title)
}

func TestPipelineFailedSendsToEveryDeviceOfTheUsers(t *testing.T) {
	f := newFakeStore()
	f.addUser(&model.User{ID: 1}, nil, "", "phone", "tablet")
	f.addUser(&model.User{ID: 2}, nil, "", "other")
	relay := &fakeRelay{}
	svc := New(t.Context(), f, Config{RelayURL: relay.start(t), ServerHost: "https://ci.example.com"})

	svc.PipelineFailed(testRepo, &model.Pipeline{ID: 9, Number: 813, Event: model.EventPush, Branch: "main"}, []int64{1})
	svc.Close()

	got := relay.received()
	require.Len(t, got, 2)
	assert.Equal(t, KindFailure, got[0].Kind)
	assert.Equal(t, "Pipeline failed: main", got[0].Title)
	assert.NotEqual(t, (&Service{serverHost: "https://ci.example.com"}).message(KindApproval, "", testRepo, &model.Pipeline{Number: 813}).CollapseID, got[0].CollapseID,
		"approval and failure of one pipeline do not replace each other")
}

func TestNilServiceSendsNothing(t *testing.T) {
	var svc *Service
	svc.WorkflowApprovalWaiting(&model.Workflow{})
	svc.PipelineApprovalWaiting(testRepo, &model.Pipeline{})
	svc.PipelineFailed(testRepo, &model.Pipeline{}, []int64{1})
	svc.Close()
}

func TestFullQueueDropsInsteadOfBlocking(t *testing.T) {
	f := newFakeStore()
	f.addUser(&model.User{ID: 1}, nil, "", "phone")
	release := make(chan struct{})
	var mu sync.Mutex
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		mu.Lock()
		count++
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	svc := New(t.Context(), f, Config{RelayURL: srv.URL, Workers: 1, QueueSize: 1})

	// One event is with the worker, one waits; the others are dropped without blocking.
	for range 5 {
		svc.PipelineFailed(testRepo, &model.Pipeline{Number: 1, Event: model.EventPush, Branch: "main"}, []int64{1})
	}
	close(release)
	svc.Close()
	mu.Lock()
	defer mu.Unlock()
	assert.LessOrEqual(t, count, 2)
	assert.GreaterOrEqual(t, count, 1)
}

func TestTruncate(t *testing.T) {
	assert.Equal(t, "abc", truncate("abc", 3))
	assert.Equal(t, "ab…", truncate("abcd", 3))
	assert.Equal(t, "äö…", truncate("äöüß", 3))
}

func TestFailureSubject(t *testing.T) {
	assert.Equal(t, "main", failureSubject(&model.Pipeline{Event: model.EventPush, Branch: "main"}))
	assert.Equal(t, "nightly", failureSubject(&model.Pipeline{Event: model.EventCron, Sender: "nightly"}))
	assert.Equal(t, "v1.2.0", failureSubject(&model.Pipeline{Event: model.EventTag, Ref: "refs/tags/v1.2.0"}))
}
