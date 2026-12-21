// Copyright 2025 Crow CI Authors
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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

func TestGetUserCronList_OnlyListsReposTheUserCanPushTo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	user := &model.User{ID: 1, Login: "bob"}
	repo := &model.Repo{ID: 5, FullName: "org/writable", Owner: "org", Branch: "main"}

	mockStore := new(store_mocks.MockStore)
	mockStore.On("RepoList", user, true, true).Return([]*model.Repo{repo}, nil).Once()
	mockStore.On("UserCronList", []int64{repo.ID}, "", mock.Anything).
		Return([]*model.Cron{{ID: 9, Name: "nightly", RepoID: repo.ID}}, nil)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
	c.Set("store", mockStore)
	c.Set("user", user)

	output, err := GetUserCronList(testCtx(c), &GetUserCronListInput{
		PaginationParams: PaginationParams{Page: 1, PerPage: 50},
	})
	require.NoError(t, err)
	require.Len(t, output.Body, 1)
	assert.Equal(t, repo.FullName, output.Body[0].RepoName)
	mockStore.AssertExpectations(t)
}
