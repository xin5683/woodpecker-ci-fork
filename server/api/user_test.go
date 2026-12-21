package api

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"codefloe.com/crowci/crow/v7/server/model"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

// The overview lists the repos the user is a member of, read-only members
// included, otherwise read-only org members never see their org repos
// (issue #1225). Repos the user hid stay out of it.
func TestListActiveReposWithPipelinesListsMemberRepos(t *testing.T) {
	user := &model.User{ID: 1, Login: "joe"}

	readOnlyRepo := &model.Repo{ID: 42, FullName: "org/repo", IsActive: true}

	mockStore := store_mocks.NewMockStore(t)
	mockStore.On("RepoListMember", user, false).Return([]*model.Repo{readOnlyRepo}, nil)
	mockStore.On("GetRepoLatestPipelines", []int64{readOnlyRepo.ID}).Return([]*model.Pipeline{}, nil)

	repos, err := listActiveReposWithPipelines(mockStore, user, false)
	assert.NoError(t, err)
	assert.Len(t, repos, 1)
	assert.Equal(t, readOnlyRepo.ID, repos[0].ID)
	assert.False(t, repos[0].Hidden)
}

func TestListActiveReposWithPipelinesIncludesHiddenOnRequest(t *testing.T) {
	user := &model.User{ID: 1, Login: "joe"}

	shown := &model.Repo{ID: 1, FullName: "org/shown", IsActive: true}
	hidden := &model.Repo{ID: 2, FullName: "org/hidden", IsActive: true}

	mockStore := store_mocks.NewMockStore(t)
	mockStore.On("RepoListMember", user, false).Return([]*model.Repo{shown}, nil)
	mockStore.On("RepoListMember", user, true).Return([]*model.Repo{hidden}, nil)
	mockStore.On("GetRepoLatestPipelines", []int64{shown.ID, hidden.ID}).Return([]*model.Pipeline{}, nil)

	repos, err := listActiveReposWithPipelines(mockStore, user, true)
	assert.NoError(t, err)
	if assert.Len(t, repos, 2) {
		assert.False(t, repos[0].Hidden)
		assert.Equal(t, hidden.ID, repos[1].ID)
		assert.True(t, repos[1].Hidden)
	}
}
