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

package grpc

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/forge/forgejo"
	"codefloe.com/crowci/crow/v7/server/model"
	manager_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
)

// TestUpdateForgeStatusRecordsRefusedStatus is the regression test for
// codefloe.com/crowci/crow#1794. Forgejo refuses a commit status when the
// user whose token sends it cannot write to the repository, which is the case
// once a repository moved to an org that user is no member of. Crow only
// logged that, so the pipeline looked fine while the commit had no status.
//
// The forge here is a real Forgejo client against a server that answers like
// Forgejo does, and the store is a real database, so the test reads what the
// API serves for the pipeline afterwards.
func TestUpdateForgeStatusRecordsRefusedStatus(t *testing.T) {
	var answer, asked atomic.Int32
	forgeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/repos/other/widgets/statuses/0123abc" {
			t.Errorf("unexpected forge request: %s %s", r.Method, r.URL.Path)
		}
		asked.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(int(answer.Load()))
		if answer.Load() == http.StatusForbidden {
			_, _ = w.Write([]byte(`{"message":"user should have a permission to write to a repo"}`))
		}
	}))
	t.Cleanup(forgeServer.Close)

	_forge, err := forgejo.New(forgejo.Opts{URL: forgeServer.URL})
	require.NoError(t, err)

	db, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })
	require.NoError(t, db.Migrate(t.Context(), true))

	const forgeID = int64(1)
	user := &model.User{Login: "alice", Hash: "alice-hash", ForgeID: forgeID}
	require.NoError(t, db.CreateUser(user))
	require.NoError(t, db.UserForgeCreate(&model.UserForge{
		UserID:        user.ID,
		ForgeID:       forgeID,
		ForgeRemoteID: "11",
		ForgeLogin:    "alice",
		AccessToken:   "token-of-alice",
		// The token is fresh, so nothing tries to refresh it.
		Expiry:   time.Now().Add(24 * time.Hour).Unix(),
		LinkedAt: time.Now().Unix(),
	}))
	repo := &model.Repo{
		UserID: user.ID, ForgeID: forgeID, ForgeRemoteID: "21",
		Owner: "other", Name: "widgets", FullName: "other/widgets", IsActive: true,
	}
	require.NoError(t, db.CreateRepo(repo))
	pipeline := &model.Pipeline{
		RepoID: repo.ID, Event: model.EventPush, Status: model.StatusRunning,
		Commit: "0123abc", Branch: "main", Ref: "refs/heads/main",
	}
	require.NoError(t, db.CreatePipeline(pipeline))
	workflow := &model.Workflow{PipelineID: pipeline.ID, PID: 1, Name: "test", State: model.StatusSuccess}

	origManager := server.Config.Services.Manager
	t.Cleanup(func() { server.Config.Services.Manager = origManager })
	mockMgr := manager_mocks.NewMockManager(t)
	mockMgr.On("ForgeFromRepo", repo).Return(_forge, nil)
	server.Config.Services.Manager = mockMgr

	rpc := &RPC{store: db, metrics: newTestGRPCMetrics()}

	// A forge that is down says nothing about the user's access.
	answer.Store(http.StatusBadGateway)
	rpc.updateForgeStatus(t.Context(), repo, pipeline, workflow)
	require.Equal(t, int32(1), asked.Load(), "the forge must have been asked")
	stored, err := db.GetPipeline(pipeline.ID)
	require.NoError(t, err)
	require.Empty(t, stored.Errors, "only a refused commit status is worth a warning")

	answer.Store(http.StatusForbidden)
	rpc.updateForgeStatus(t.Context(), repo, pipeline, workflow)
	require.Equal(t, int32(2), asked.Load(), "the forge must have been asked and have refused")

	stored, err = db.GetPipeline(pipeline.ID)
	require.NoError(t, err)
	require.Len(t, stored.Errors, 1, "a refused commit status must show among the pipeline's warnings")
	warning := stored.Errors[0]
	assert.True(t, warning.IsWarning, "the pipeline itself ran, so this must not count as an error")
	assert.Contains(t, warning.Message, "`alice`", "the warning names the user whose token was refused")
	assert.Contains(t, warning.Message, "crow repo chown other/widgets", "the warning says how to take the repository over")
	assert.NotContains(t, warning.Message, "user should have a permission", "the forge's answer stays in the server log")
	assert.Equal(t, model.StatusRunning, stored.Status, "recording the warning must not touch the pipeline's state")

	// Every workflow of a pipeline sends several statuses: they share one warning.
	fresh, err := db.GetPipeline(pipeline.ID)
	require.NoError(t, err)
	rpc.updateForgeStatus(t.Context(), repo, fresh, workflow)
	require.Equal(t, int32(3), asked.Load())
	stored, err = db.GetPipeline(pipeline.ID)
	require.NoError(t, err)
	assert.Len(t, stored.Errors, 1)
}
