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

package datastore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func TestArtifacts(t *testing.T) {
	store, closer := newTestStore(t, new(model.Artifact), new(model.Repo))
	defer closer()

	require.NoError(t, store.CreateRepo(&model.Repo{ID: 1, OrgID: 10, UserID: 1, Owner: "o", Name: "a", FullName: "o/a", ForgeRemoteID: "1"}))
	require.NoError(t, store.CreateRepo(&model.Repo{ID: 2, OrgID: 20, UserID: 1, Owner: "o", Name: "b", FullName: "o/b", ForgeRemoteID: "2"}))

	create := func(repoID, pipelineID, workflowID int64, name string, size int64, committed bool, created, expires int64) *model.Artifact {
		entry := &model.Artifact{RepoID: repoID, PipelineID: pipelineID, WorkflowID: workflowID, Name: name, Size: size, Committed: committed, Created: created, Expires: expires}
		require.NoError(t, store.ArtifactCreate(entry))
		return entry
	}
	first := create(1, 100, 1000, "logs", 10, true, 5, 50)
	second := create(1, 101, 1001, "logs", 20, true, 6, 500)
	pending := create(1, 101, 1001, "report", 30, false, 7, 500)
	other := create(2, 200, 2000, "logs", 40, true, 8, 500)

	assert.ErrorIs(t, store.ArtifactCreate(&model.Artifact{RepoID: 1, WorkflowID: 1000, Name: "logs"}), types.ErrConflict)

	found, err := store.ArtifactFind(1001, "report")
	require.NoError(t, err)
	assert.Equal(t, pending.ID, found.ID)
	_, err = store.ArtifactFind(1001, "missing")
	assert.ErrorIs(t, err, types.RecordNotExist)

	t.Run("list leaves out pending uploads, newest first", func(t *testing.T) {
		entries, err := store.ArtifactList(1, 0, &model.ListOptions{Page: 1, PerPage: 10})
		require.NoError(t, err)
		require.Len(t, entries, 2)
		assert.Equal(t, second.ID, entries[0].ID)

		entries, err = store.ArtifactList(1, 100, &model.ListOptions{Page: 1, PerPage: 10})
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, first.ID, entries[0].ID)
	})

	t.Run("sizes include pending uploads", func(t *testing.T) {
		for _, test := range []struct {
			filter model.ArtifactFilter
			size   int64
		}{
			{model.ArtifactFilter{}, 100},
			{model.ArtifactFilter{RepoID: 1}, 60},
			{model.ArtifactFilter{OrgID: 20}, 40},
			{model.ArtifactFilter{PipelineID: 101}, 50},
		} {
			size, err := store.ArtifactSize(test.filter)
			require.NoError(t, err)
			assert.Equal(t, test.size, size)
		}

		byOrg, err := store.ArtifactSizesByOrg()
		require.NoError(t, err)
		assert.Len(t, byOrg, 2)
		byRepo, err := store.ArtifactSizesByRepo(10)
		require.NoError(t, err)
		require.Len(t, byRepo, 1)
		assert.Equal(t, int64(1), byRepo[0].RepoID)
		assert.Equal(t, int64(60), byRepo[0].Size)
		assert.Equal(t, int64(3), byRepo[0].Entries)
	})

	t.Run("stale lists expired and abandoned artifacts", func(t *testing.T) {
		stale, err := store.ArtifactListStale(100, 7, 10)
		require.NoError(t, err)
		require.Len(t, stale, 2)
		assert.Equal(t, first.ID, stale[0].ID)
		assert.Equal(t, pending.ID, stale[1].ID)

		stale, err = store.ArtifactListStale(100, 7, 1)
		require.NoError(t, err)
		assert.Len(t, stale, 1)
	})

	t.Run("update and delete", func(t *testing.T) {
		pending.Committed = true
		pending.SHA256 = "abc"
		require.NoError(t, store.ArtifactUpdate(pending))
		got, err := store.ArtifactGet(pending.ID)
		require.NoError(t, err)
		assert.True(t, got.Committed)
		assert.Equal(t, "abc", got.SHA256)

		require.NoError(t, store.ArtifactDelete(other.ID))
		_, err = store.ArtifactGet(other.ID)
		assert.ErrorIs(t, err, types.RecordNotExist)
		assert.ErrorIs(t, store.ArtifactDelete(other.ID), types.RecordNotExist)

		all, err := store.ArtifactListAll(model.ArtifactFilter{RepoID: 1})
		require.NoError(t, err)
		assert.Len(t, all, 3)
	})
}
