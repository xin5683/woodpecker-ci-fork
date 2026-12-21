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

package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/api"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	"codefloe.com/crowci/crow/v7/server/queue"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	services_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

const adminNoPermForgeID = int64(1)

// The adminNoPermFixture holds the API router on an in-memory store with a
// private repository, its owner and an instance admin who has no permission
// row on it. The forge answers for the owner only.
type adminNoPermFixture struct {
	t     *testing.T
	store store.Store
	forge *forge_mocks.MockForge
	queue *queue_mocks.MockQueue
	admin *model.User
	repo  *model.Repo
}

// The two ways an instance admin ends up without a permission from the forge.
var adminNoPermCases = []struct {
	name string
	// The forge the admin's own token belongs to.
	adminForgeID int64
}{
	{name: "admin is not a member on the forge", adminForgeID: adminNoPermForgeID},
	{name: "admin has no token for the forge", adminForgeID: adminNoPermForgeID + 1},
}

func newAdminNoPermFixture(t *testing.T, adminForgeID int64) *adminNoPermFixture {
	t.Helper()
	s, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	require.NoError(t, s.Migrate(context.Background(), false))
	t.Cleanup(func() { _ = s.Close() })

	expiry := time.Now().Add(time.Hour).Unix()
	owner := &model.User{Login: "owner", Hash: "owner-hash", ForgeID: adminNoPermForgeID, ForgeRemoteID: "1", AccessToken: "owner-token", Expiry: expiry}
	admin := &model.User{Login: "admin", Hash: "admin-hash", ForgeID: adminForgeID, ForgeRemoteID: "2", AccessToken: "admin-token", Expiry: expiry, Admin: true}
	require.NoError(t, s.CreateUser(owner))
	require.NoError(t, s.CreateUser(admin))
	org := &model.Org{Name: "org", ForgeID: adminNoPermForgeID}
	require.NoError(t, s.OrgCreate(org))
	repo := &model.Repo{
		ForgeID: adminNoPermForgeID, ForgeRemoteID: "10", Owner: "org", Name: "repo", FullName: "org/repo",
		OrgID: org.ID, UserID: owner.ID, Hash: "repo-hash", IsActive: true, IsSCMPrivate: true,
		Visibility: model.VisibilityPrivate,
	}
	require.NoError(t, s.CreateRepo(repo))

	isUser := func(want *model.User) any {
		return mock.MatchedBy(func(u *model.User) bool { return u.ID == want.ID })
	}
	f := forge_mocks.NewMockForge(t)
	// The admin is no member of the repository's organization.
	f.On("Repo", mock.Anything, isUser(admin), repo.ForgeRemoteID, repo.Owner, repo.Name).
		Return(nil, errors.New("404 Not Found")).Maybe()
	f.On("Repo", mock.Anything, isUser(owner), repo.ForgeRemoteID, repo.Owner, repo.Name).
		Return(&model.Repo{
			ForgeRemoteID: repo.ForgeRemoteID, Owner: repo.Owner, Name: repo.Name, FullName: repo.FullName,
			IsSCMPrivate: true, Perm: &model.Perm{Pull: true, Push: true, Admin: true},
		}, nil).Maybe()
	f.On("Status", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

	manager := services_mocks.NewMockManager(t)
	manager.On("ForgeFromRepo", mock.Anything).Return(f, nil).Maybe()
	manager.On("ForgeByID", adminNoPermForgeID).Return(f, nil).Maybe()
	q := queue_mocks.NewMockQueue(t)

	prev := server.Config.Services
	server.Config.Services.Manager = manager
	server.Config.Services.Queue = q
	server.Config.Services.Pubsub = pubsub.New()
	t.Cleanup(func() { server.Config.Services = prev })

	return &adminNoPermFixture{t: t, store: s, forge: f, queue: q, admin: admin, repo: repo}
}

// The gate helper adds a pipeline with one workflow waiting for approval and
// returns the path of that gate.
func (f *adminNoPermFixture) gate() (*model.Workflow, string) {
	f.t.Helper()
	pl := &model.Pipeline{RepoID: f.repo.ID, Status: model.StatusBlocked}
	require.NoError(f.t, f.store.CreatePipeline(pl))
	wf := &model.Workflow{PipelineID: pl.ID, PID: 1, Name: "deploy", State: model.StatusBlocked, RequiresApproval: true, ApprovalState: model.ApprovalPending}
	require.NoError(f.t, f.store.WorkflowsCreate([]*model.Workflow{wf}))
	return wf, repoPath(f.repo, "/pipelines/"+strconv.FormatInt(pl.Number, 10)+"/workflows/"+strconv.FormatInt(wf.ID, 10))
}

// The do helper sends the request as the instance admin.
func (f *adminNoPermFixture) do(method, path string) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	w := httptest.NewRecorder()
	newTestEngine(f.t, f.store, f.admin, nil).ServeHTTP(w, req)
	return w
}

func (f *adminNoPermFixture) post(path string) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.do(http.MethodPost, path)
}

// The approvable helper returns the IDs of the gates the web UI enables the
// approve and decline buttons for.
func (f *adminNoPermFixture) approvable() []int64 {
	f.t.Helper()
	w := f.do(http.MethodGet, "/api/v1/user/approvals/pending")
	require.Equal(f.t, http.StatusOK, w.Code, w.Body.String())
	var body api.GetUserPendingApprovalsBody
	require.NoError(f.t, json.Unmarshal(w.Body.Bytes(), &body))
	ids := []int64{}
	for _, item := range body.Approvals {
		ids = append(ids, item.Workflow.ID)
	}
	return ids
}

func (f *adminNoPermFixture) requireNoPermRow() {
	f.t.Helper()
	_, err := f.store.PermFind(f.admin, f.repo)
	require.ErrorIs(f.t, err, types.RecordNotExist)
}

// An instance admin passes the repository guards without a permission row.
// The handlers behind the guards have to cope with that as well, see #1789.
func TestInstanceAdminWithoutStoredPermission(t *testing.T) {
	for _, tc := range adminNoPermCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("repair recreates the webhook", func(t *testing.T) {
				f := newAdminNoPermFixture(t, tc.adminForgeID)
				f.requireNoPermRow()
				f.forge.On("Deactivate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
				f.forge.On("Activate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()

				w := f.post(repoPath(f.repo, "/repair"))

				assert.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
				// The owner's permission from the forge is not the admin's.
				f.requireNoPermRow()
			})

			t.Run("approve a gate without approvers", func(t *testing.T) {
				f := newAdminNoPermFixture(t, tc.adminForgeID)
				wf, path := f.gate()
				f.queue.On("SetApprovalState", mock.Anything, strconv.FormatInt(wf.ID, 10), model.ApprovalApproved).Return(nil).Once()
				assert.Equal(t, []int64{wf.ID}, f.approvable())

				w := f.post(path + "/approve")

				assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
				got, err := f.store.WorkflowLoad(wf.ID)
				require.NoError(t, err)
				assert.Equal(t, model.ApprovalApproved, got.ApprovalState)
			})

			t.Run("decline a gate without approvers", func(t *testing.T) {
				f := newAdminNoPermFixture(t, tc.adminForgeID)
				wf, path := f.gate()
				f.queue.On("SetApprovalState", mock.Anything, strconv.FormatInt(wf.ID, 10), model.ApprovalDeclined).Return(nil).Once()
				f.queue.On("Evict", mock.Anything, strconv.FormatInt(wf.ID, 10)).Return(queue.ErrNotFound).Once()

				w := f.post(path + "/decline")

				assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
				got, err := f.store.WorkflowLoad(wf.ID)
				require.NoError(t, err)
				assert.Equal(t, model.ApprovalDeclined, got.ApprovalState)
			})

			t.Run("approver list still binds the admin", func(t *testing.T) {
				f := newAdminNoPermFixture(t, tc.adminForgeID)
				wf, path := f.gate()
				wf.ApprovalUsers = model.JSONSliceString{"someone-else"}
				require.NoError(t, f.store.WorkflowUpdate(wf))
				assert.Empty(t, f.approvable())

				w := f.post(path + "/approve")

				assert.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
			})
		})
	}
}
