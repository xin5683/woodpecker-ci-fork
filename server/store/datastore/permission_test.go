// Copyright 2018 Drone.IO Inc.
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

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func TestPermFind(t *testing.T) {
	store, closer := newTestStore(t, new(model.Repo), new(model.Perm), new(model.User))
	defer closer()

	user := &model.User{ID: 1}
	repo := &model.Repo{
		UserID:        1,
		FullName:      "bradrydzewski/test",
		Owner:         "bradrydzewski",
		Name:          "test",
		ForgeRemoteID: "1",
	}
	assert.NoError(t, store.CreateRepo(repo))

	err := store.PermUpsert(
		&model.Perm{
			UserID: user.ID,
			RepoID: repo.ID,
			Repo:   repo,
			Pull:   true,
			Push:   false,
			Admin:  false,
		},
	)
	assert.NoError(t, err)

	perm, err := store.PermFind(user, repo)
	assert.NoError(t, err)
	assert.True(t, perm.Pull)
	assert.False(t, perm.Push)
	assert.False(t, perm.Admin)
}

func TestPermUpsert(t *testing.T) {
	store, closer := newTestStore(t, new(model.Repo), new(model.Perm), new(model.User))
	defer closer()

	user := &model.User{ID: 1}
	repo := &model.Repo{
		UserID:        1,
		FullName:      "bradrydzewski/test",
		Owner:         "bradrydzewski",
		Name:          "test",
		ForgeRemoteID: "1",
	}
	assert.NoError(t, store.CreateRepo(repo))

	err := store.PermUpsert(
		&model.Perm{
			UserID: user.ID,
			RepoID: repo.ID,
			Repo:   repo,
			Pull:   true,
			Push:   false,
			Admin:  false,
		},
	)
	assert.NoError(t, err)

	perm, err := store.PermFind(user, repo)
	assert.NoError(t, err)
	assert.True(t, perm.Pull)
	assert.False(t, perm.Push)
	assert.False(t, perm.Admin)

	//
	// this will attempt to replace the existing permissions
	// using the insert or replace logic.
	//

	err = store.PermUpsert(
		&model.Perm{
			UserID: user.ID,
			RepoID: repo.ID,
			Repo:   repo,
			Pull:   true,
			Push:   true,
			Admin:  true,
		},
	)
	assert.NoError(t, err)

	perm, err = store.PermFind(user, repo)
	assert.NoError(t, err)
	assert.True(t, perm.Pull)
	assert.True(t, perm.Push)
	assert.True(t, perm.Admin)
}

func TestRepoListMemberAndHidden(t *testing.T) {
	store, closer := newTestStore(t, new(model.Repo), new(model.Perm), new(model.User))
	defer closer()

	user := &model.User{ID: 1}
	newRepo := func(name string, forgeID int64) *model.Repo {
		repo := &model.Repo{
			UserID:        2,
			ForgeID:       forgeID,
			FullName:      "org/" + name,
			Owner:         "org",
			Name:          name,
			ForgeRemoteID: model.ForgeRemoteID(name),
			IsActive:      true,
		}
		assert.NoError(t, store.CreateRepo(repo))
		return repo
	}
	member := newRepo("member", 1)
	visited := newRepo("visited", 1)
	other := newRepo("other", 2)

	assert.NoError(t, store.PermUpsert(&model.Perm{UserID: user.ID, RepoID: member.ID, Pull: true, Member: true}))
	assert.NoError(t, store.PermUpsert(&model.Perm{UserID: user.ID, RepoID: visited.ID, Pull: true, Push: true, Admin: true}))
	assert.NoError(t, store.PermUpsert(&model.Perm{UserID: user.ID, RepoID: other.ID, Pull: true, Member: true}))

	names := func(hidden bool) []string {
		repos, err := store.RepoListMember(user, hidden)
		assert.NoError(t, err)
		result := make([]string, 0, len(repos))
		for _, r := range repos {
			result = append(result, r.Name)
		}
		return result
	}

	// Only the repos the user is a member of are listed, whatever the access.
	assert.Equal(t, []string{"member", "other"}, names(false))
	assert.Empty(t, names(true))

	// A sync from a single repo keeps membership and the hidden flag.
	assert.NoError(t, store.PermSetHidden(user.ID, member.ID, true))
	assert.NoError(t, store.PermUpsert(&model.Perm{UserID: user.ID, RepoID: member.ID, Pull: true}))
	assert.Equal(t, []string{"other"}, names(false))
	assert.Equal(t, []string{"member"}, names(true))

	assert.NoError(t, store.PermSetHidden(user.ID, member.ID, false))
	assert.Equal(t, []string{"member", "other"}, names(false))

	// Hiding a repo the user has no permission row for is reported.
	assert.ErrorIs(t, store.PermSetHidden(user.ID, 999, true), types.RecordNotExist)

	// The login sync takes membership away from the repos the forge no longer
	// lists, on that forge only.
	assert.NoError(t, store.PermResetMembership(user.ID, 1, []int64{}))
	assert.Equal(t, []string{"other"}, names(false))
	assert.NoError(t, store.PermUpsert(&model.Perm{UserID: user.ID, RepoID: member.ID, Pull: true, Member: true}))
	assert.NoError(t, store.PermResetMembership(user.ID, 1, []int64{member.ID}))
	assert.Equal(t, []string{"member", "other"}, names(false))
}
