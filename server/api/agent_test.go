// Copyright 2024 Woodpecker Authors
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
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline"
	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/queue"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	mocks_manager "codefloe.com/crowci/crow/v7/server/services/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	"codefloe.com/crowci/crow/v7/server/store/types"
	"codefloe.com/crowci/crow/v7/version"
)

var fakeAgent = &model.Agent{
	ID:         1,
	Name:       "test-agent",
	OwnerID:    1,
	NoSchedule: false,
}

// testCtx creates a context.Context that embeds the gin context,
// as expected by the ginCtx() helper used in huma handlers.
func testCtx(c *gin.Context) context.Context {
	if c.Request == nil {
		c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
	}
	return context.WithValue(c.Request.Context(), GinContextKey(), c)
}

func TestGetAgents(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("should get agents", func(t *testing.T) {
		retiredAgent := *fakeAgent
		retiredAgent.Retired = true
		retiredAgent.RetireOnExit = true
		agents := []*model.Agent{&retiredAgent}

		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentList", mock.Anything).Return(agents, nil)

		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Info", mock.Anything).Return(queue.InfoT{})
		server.Config.Services.Queue = mockQueue

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)

		output, err := GetAgents(testCtx(c), &GetAgentsInput{PaginationParams: PaginationParams{Page: 1, PerPage: 50}})

		mockStore.AssertCalled(t, "AgentList", mock.Anything)
		mockQueue.AssertCalled(t, "Info", mock.Anything)
		assert.NoError(t, err)
		assert.NotNil(t, output)
		assert.Len(t, output.Body, 1)
		assert.Equal(t, fakeAgent.ID, output.Body[0].ID)
		assert.Equal(t, fakeAgent.Name, output.Body[0].Name)
		assert.Equal(t, 0, output.Body[0].RunningWorkflows)

		payload, err := json.Marshal(output.Body)
		require.NoError(t, err)
		var response []map[string]any
		require.NoError(t, json.Unmarshal(payload, &response))
		require.Len(t, response, 1)
		assert.Equal(t, true, response[0]["retired"])
		assert.Equal(t, true, response[0]["retire_on_exit"])
	})

	t.Run("should name the organizations of agents for admins only", func(t *testing.T) {
		scoped := *fakeAgent
		scoped.OrgIDs = model.JSONSliceInt64{7, 8}
		global := *fakeAgent
		global.ID = 2
		sibling := *fakeAgent
		sibling.ID = 3
		sibling.OrgIDs = model.JSONSliceInt64{7}
		agents := []*model.Agent{&scoped, &global, &sibling}

		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Info", mock.Anything).Return(queue.InfoT{})
		server.Config.Services.Queue = mockQueue

		list := func(user *model.User) ([]model.AgentWithStats, *store_mocks.MockStore) {
			mockStore := new(store_mocks.MockStore)
			mockStore.On("AgentList", mock.Anything).Return(agents, nil)
			mockStore.On("OrgGet", int64(7)).Return(&model.Org{ID: 7, Name: "acme"}, nil)
			mockStore.On("OrgGet", int64(8)).Return(nil, types.RecordNotExist)

			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set("store", mockStore)
			c.Set("user", user)
			c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)

			output, err := GetAgents(testCtx(c), &GetAgentsInput{PaginationParams: PaginationParams{Page: 1, PerPage: 50}})
			require.NoError(t, err)
			require.Len(t, output.Body, 3)
			return output.Body, mockStore
		}

		body, mockStore := list(&model.User{ID: 1, Admin: true})
		// The missing org is left out and each org is looked up once.
		assert.Equal(t, []model.AgentOrg{{ID: 7, Name: "acme"}}, body[0].Orgs)
		assert.Empty(t, body[1].Orgs)
		assert.Equal(t, []model.AgentOrg{{ID: 7, Name: "acme"}}, body[2].Orgs)
		mockStore.AssertNumberOfCalls(t, "OrgGet", 2)

		body, mockStore = list(&model.User{ID: 1})
		assert.Empty(t, body[0].Orgs)
		mockStore.AssertNotCalled(t, "OrgGet", mock.Anything)
	})
}

func TestGetAgent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("should get agent", func(t *testing.T) {
		agent := *fakeAgent
		agent.RetireOnExit = true
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(&agent, nil)
		mockStore.On("AgentList", mock.Anything).Return([]*model.Agent{&agent}, nil)

		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Info", mock.Anything).Return(queue.InfoT{})
		server.Config.Services.Queue = mockQueue

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)

		output, err := GetAgent(testCtx(c), &GetAgentInput{AgentID: 1})

		mockStore.AssertCalled(t, "AgentFind", int64(1))
		mockQueue.AssertCalled(t, "Info", mock.Anything)
		assert.NoError(t, err)
		assert.NotNil(t, output)
		assert.Equal(t, fakeAgent.ID, output.Body.ID)
		assert.Equal(t, fakeAgent.Name, output.Body.Name)
		assert.Equal(t, 0, output.Body.RunningWorkflows)

		payload, err := json.Marshal(output.Body)
		require.NoError(t, err)
		var response map[string]any
		require.NoError(t, json.Unmarshal(payload, &response))
		assert.Equal(t, false, response["retired"])
		assert.Equal(t, true, response["retire_on_exit"])
	})

	t.Run("should return not found for non-existent agent", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(2)).Return((*model.Agent)(nil), types.RecordNotExist)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)

		output, err := GetAgent(testCtx(c), &GetAgentInput{AgentID: 2})

		assert.Nil(t, output)
		assert.Error(t, err)
		var humaErr huma.StatusError
		if errors.As(err, &humaErr) {
			assert.Equal(t, http.StatusNotFound, humaErr.GetStatus())
		}
	})
}

func TestPatchAgent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("should update agent", func(t *testing.T) {
		updatedAgent := *fakeAgent
		updatedAgent.Name = "updated-agent"

		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(fakeAgent, nil)
		mockStore.On("AgentUpdate", mock.AnythingOfType("*model.Agent")).Return(nil)

		mockManager := new(mocks_manager.MockManager)
		server.Config.Services.Manager = mockManager

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodPatch, "/", nil)
		c.Request.Header.Set("Content-Type", "application/json")

		output, err := PatchAgent(testCtx(c), &PatchAgentInput{
			AgentID: 1,
			Body:    PatchAgentBody{Name: "updated-agent"},
		})

		mockStore.AssertCalled(t, "AgentFind", int64(1))
		mockStore.AssertCalled(t, "AgentUpdate", mock.AnythingOfType("*model.Agent"))
		assert.NoError(t, err)
		assert.NotNil(t, output)
		assert.Equal(t, "updated-agent", output.Body.Name)
	})

	t.Run("should store the drain before kicking the agent's polls", func(t *testing.T) {
		var calls []string
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1, Name: "agent"}, nil)
		mockStore.On("AgentUpdate", mock.MatchedBy(func(agent *model.Agent) bool {
			return agent.NoSchedule
		})).Run(func(mock.Arguments) { calls = append(calls, "AgentUpdate") }).Return(nil)

		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("KickAgentWorkers", int64(1)).Run(func(mock.Arguments) { calls = append(calls, "KickAgentWorkers") }).Return()
		server.Config.Services.Queue = mockQueue

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodPatch, "/", nil)

		_, err := PatchAgent(testCtx(c), &PatchAgentInput{
			AgentID: 1,
			Body:    PatchAgentBody{Name: "agent", NoSchedule: true},
		})

		require.NoError(t, err)
		assert.Equal(t, []string{"AgentUpdate", "KickAgentWorkers"}, calls)
	})

	t.Run("should not kick the agent's polls when the drain is not stored", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1, Name: "agent"}, nil)
		mockStore.On("AgentUpdate", mock.Anything).Return(errors.New("conflict"))

		mockQueue := new(queue_mocks.MockQueue)
		server.Config.Services.Queue = mockQueue

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodPatch, "/", nil)

		_, err := PatchAgent(testCtx(c), &PatchAgentInput{
			AgentID: 1,
			Body:    PatchAgentBody{Name: "agent", NoSchedule: true},
		})

		require.Error(t, err)
		mockQueue.AssertNotCalled(t, "KickAgentWorkers", mock.Anything)
	})
}

func TestPostAgent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("should create agent", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentCreate", mock.AnythingOfType("*model.Agent")).Return(nil)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Set("user", &model.User{ID: 1})
		c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)
		c.Request.Header.Set("Content-Type", "application/json")

		output, err := PostAgent(testCtx(c), &PostAgentInput{
			Body: PostAgentBody{Name: "new-agent"},
		})

		mockStore.AssertCalled(t, "AgentCreate", mock.AnythingOfType("*model.Agent"))
		assert.NoError(t, err)
		assert.NotNil(t, output)
		assert.Equal(t, "new-agent", output.Body.Name)
		assert.NotEmpty(t, output.Body.Token)
	})
}

func TestDeleteAgent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("should delete agent", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(fakeAgent, nil)
		mockStore.On("AgentDelete", mock.AnythingOfType("*model.Agent")).Return(nil)

		mockManager := new(mocks_manager.MockManager)
		server.Config.Services.Manager = mockManager

		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Info", mock.Anything).Return(queue.InfoT{})
		mockQueue.On("KickAgentWorkers", int64(1)).Return()
		server.Config.Services.Queue = mockQueue

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodDelete, "/", nil)

		_, err := DeleteAgent(testCtx(c), &DeleteAgentInput{AgentID: 1})

		mockStore.AssertCalled(t, "AgentFind", int64(1))
		mockStore.AssertCalled(t, "AgentDelete", mock.AnythingOfType("*model.Agent"))
		mockQueue.AssertCalled(t, "KickAgentWorkers", int64(1))
		assert.NoError(t, err)
	})

	t.Run("should not delete agent with running tasks", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(fakeAgent, nil)

		mockManager := new(mocks_manager.MockManager)
		server.Config.Services.Manager = mockManager

		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Info", mock.Anything).Return(queue.InfoT{
			Running: []*model.Task{{AgentID: 1}},
		})
		server.Config.Services.Queue = mockQueue

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodDelete, "/", nil)

		_, err := DeleteAgent(testCtx(c), &DeleteAgentInput{AgentID: 1})

		mockStore.AssertCalled(t, "AgentFind", int64(1))
		mockStore.AssertNotCalled(t, "AgentDelete", mock.Anything)
		assert.Error(t, err)
		var humaErr huma.StatusError
		if errors.As(err, &humaErr) {
			assert.Equal(t, http.StatusConflict, humaErr.GetStatus())
		}
	})
}

func TestPostOrgAgent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("create org agent should succeed", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentCreate", mock.AnythingOfType("*model.Agent")).Return(nil)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)

		// Set up a non-admin user
		c.Set("user", &model.User{
			ID:    1,
			Admin: false,
		})

		c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)
		c.Request.Header.Set("Content-Type", "application/json")

		output, err := PostOrgAgent(testCtx(c), &PostOrgAgentInput{
			OrgID: 1,
			Body:  PostAgentBody{Name: "new-agent"},
		})

		assert.NoError(t, err)
		assert.NotNil(t, output)

		// Ensure an agent was created
		mockStore.AssertCalled(t, "AgentCreate", mock.AnythingOfType("*model.Agent"))
	})
}

func TestPostAgentScopedToOrgs(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("org_ids [5,7] sets OrgIDs on created agent", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("OrgGet", int64(5)).Return(&model.Org{ID: 5}, nil)
		mockStore.On("OrgGet", int64(7)).Return(&model.Org{ID: 7}, nil)
		mockStore.On("AgentCreate", mock.AnythingOfType("*model.Agent")).Return(nil)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Set("user", &model.User{ID: 1})
		c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)

		output, err := PostAgent(testCtx(c), &PostAgentInput{
			Body: PostAgentBody{Name: "a", OrgIDs: []int64{5, 7}},
		})

		assert.NoError(t, err)
		assert.NotNil(t, output)
		assert.Equal(t, model.JSONSliceInt64{5, 7}, output.Body.OrgIDs)
		mockStore.AssertCalled(t, "OrgGet", int64(5))
		mockStore.AssertCalled(t, "OrgGet", int64(7))
		mockStore.AssertCalled(t, "AgentCreate", mock.AnythingOfType("*model.Agent"))
	})

	t.Run("no org_ids creates global agent", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentCreate", mock.AnythingOfType("*model.Agent")).Return(nil)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Set("user", &model.User{ID: 1})
		c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)

		output, err := PostAgent(testCtx(c), &PostAgentInput{
			Body: PostAgentBody{Name: "b"},
		})

		assert.NoError(t, err)
		assert.NotNil(t, output)
		assert.Empty(t, output.Body.OrgIDs)
	})

	t.Run("unknown org id returns 400", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("OrgGet", int64(999)).Return((*model.Org)(nil), errors.New("not found"))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Set("user", &model.User{ID: 1})
		c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)

		output, err := PostAgent(testCtx(c), &PostAgentInput{
			Body: PostAgentBody{Name: "c", OrgIDs: []int64{999}},
		})

		assert.Nil(t, output)
		assert.Error(t, err)
		var humaErr huma.StatusError
		if errors.As(err, &humaErr) {
			assert.Equal(t, http.StatusBadRequest, humaErr.GetStatus())
		}
	})
}

func TestPatchOrgAgentDoesNotChangeOrgIDs(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("org admin can patch multi-org agent name without changing OrgIDs", func(t *testing.T) {
		// Agent belongs to orgs 5 and 7; org admin for org 5 patches name.
		agentMultiOrg := &model.Agent{
			ID:      42,
			Name:    "old-name",
			OwnerID: 1,
			OrgIDs:  model.JSONSliceInt64{5, 7},
		}

		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(42)).Return(agentMultiOrg, nil)
		mockStore.On("AgentUpdate", mock.AnythingOfType("*model.Agent")).Return(nil)

		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Info", mock.Anything).Return(queue.InfoT{})
		server.Config.Services.Queue = mockQueue

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Set("org", &model.Org{ID: 5})
		c.Request, _ = http.NewRequest(http.MethodPatch, "/", nil)

		output, err := PatchOrgAgent(testCtx(c), &PatchOrgAgentInput{
			OrgID:   5,
			AgentID: 42,
			Body:    PatchAgentBody{Name: "new-name"},
		})

		assert.NoError(t, err)
		assert.NotNil(t, output)
		assert.Equal(t, "new-name", output.Body.Name)
		// OrgIDs must remain unchanged — org patch must not modify scope.
		assert.Equal(t, model.JSONSliceInt64{5, 7}, output.Body.OrgIDs)
	})
}

func TestDeleteOrgAgentDescopes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("agent scoped to [5,7]: delete from org 5 keeps agent with OrgIDs==[7]", func(t *testing.T) {
		agentTwoOrgs := &model.Agent{
			ID:     10,
			Name:   "multi-org-agent",
			OrgIDs: model.JSONSliceInt64{5, 7},
		}

		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(10)).Return(agentTwoOrgs, nil)
		mockStore.On("AgentUpdate", mock.AnythingOfType("*model.Agent")).Return(nil)

		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Info", mock.Anything).Return(queue.InfoT{})
		server.Config.Services.Queue = mockQueue

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Set("org", &model.Org{ID: 5})
		c.Request, _ = http.NewRequest(http.MethodDelete, "/", nil)

		_, err := DeleteOrgAgent(testCtx(c), &DeleteOrgAgentInput{OrgID: 5, AgentID: 10})

		assert.NoError(t, err)
		mockStore.AssertCalled(t, "AgentUpdate", mock.AnythingOfType("*model.Agent"))
		mockStore.AssertNotCalled(t, "AgentDelete", mock.Anything)
		// Verify remaining OrgIDs on the updated agent.
		updateCall := mockStore.Calls[1]
		updatedAgent, ok := updateCall.Arguments.Get(0).(*model.Agent)
		require.True(t, ok, "expected *model.Agent argument to AgentUpdate")
		assert.Equal(t, model.JSONSliceInt64{7}, updatedAgent.OrgIDs)
	})

	t.Run("agent scoped to [5]: delete from org 5 deletes agent", func(t *testing.T) {
		agentOneOrg := &model.Agent{
			ID:     11,
			Name:   "sole-org-agent",
			OrgIDs: model.JSONSliceInt64{5},
		}

		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(11)).Return(agentOneOrg, nil)
		mockStore.On("AgentDelete", mock.AnythingOfType("*model.Agent")).Return(nil)

		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("Info", mock.Anything).Return(queue.InfoT{})
		mockQueue.On("KickAgentWorkers", int64(11)).Return()
		server.Config.Services.Queue = mockQueue

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Set("org", &model.Org{ID: 5})
		c.Request, _ = http.NewRequest(http.MethodDelete, "/", nil)

		_, err := DeleteOrgAgent(testCtx(c), &DeleteOrgAgentInput{OrgID: 5, AgentID: 11})

		assert.NoError(t, err)
		mockStore.AssertCalled(t, "AgentDelete", mock.AnythingOfType("*model.Agent"))
		mockQueue.AssertCalled(t, "KickAgentWorkers", int64(11))
	})

	t.Run("agent scoped to [7]: delete from org 5 returns 400", func(t *testing.T) {
		agentOtherOrg := &model.Agent{
			ID:     12,
			Name:   "other-org-agent",
			OrgIDs: model.JSONSliceInt64{7},
		}

		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(12)).Return(agentOtherOrg, nil)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Set("org", &model.Org{ID: 5})
		c.Request, _ = http.NewRequest(http.MethodDelete, "/", nil)

		_, err := DeleteOrgAgent(testCtx(c), &DeleteOrgAgentInput{OrgID: 5, AgentID: 12})

		assert.Error(t, err)
		var humaErr huma.StatusError
		if errors.As(err, &humaErr) {
			assert.Equal(t, http.StatusBadRequest, humaErr.GetStatus())
		}
		mockStore.AssertNotCalled(t, "AgentDelete", mock.Anything)
		mockStore.AssertNotCalled(t, "AgentUpdate", mock.Anything)
	})
}

func TestPatchAgentOrgScope(t *testing.T) {
	gin.SetMode(gin.TestMode)

	operator := &model.User{ID: 2, Login: "op", Roles: model.JSONSliceString{string(model.RoleOperator)}}
	admin := &model.User{ID: 1, Login: "admin", Admin: true}
	ids := func(i ...int64) *[]int64 { return &i }

	tests := []struct {
		name    string
		user    *model.User
		stored  model.JSONSliceInt64
		orgIDs  *[]int64
		want    model.JSONSliceInt64
		wantErr int
	}{
		{"operator making an org agent global is forbidden", operator, model.JSONSliceInt64{5}, ids(), nil, http.StatusForbidden},
		{"operator adding an org is forbidden", operator, model.JSONSliceInt64{5}, ids(5, 7), nil, http.StatusForbidden},
		{"operator scoping a global agent is forbidden", operator, nil, ids(5), nil, http.StatusForbidden},
		{"operator sending the unchanged org set succeeds", operator, model.JSONSliceInt64{5, 7}, ids(7, 5), model.JSONSliceInt64{5, 7}, 0},
		{"operator sending an empty set for a global agent succeeds", operator, nil, ids(), nil, 0},
		{"operator omitting org_ids keeps the scope", operator, model.JSONSliceInt64{5}, nil, model.JSONSliceInt64{5}, 0},
		{"admin can make an agent global", admin, model.JSONSliceInt64{5}, ids(), model.JSONSliceInt64{}, 0},
		{"admin can change the org set", admin, model.JSONSliceInt64{5}, ids(7), model.JSONSliceInt64{7}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agent := &model.Agent{ID: 42, Name: "a", OwnerID: 1, OrgIDs: slices.Clone(tt.stored)}
			mockStore := store_mocks.NewMockStore(t)
			mockStore.On("AgentFind", int64(42)).Return(agent, nil)
			if tt.wantErr == 0 {
				mockStore.On("OrgGet", mock.Anything).Return(&model.Org{}, nil).Maybe()
				mockStore.On("AgentUpdate", mock.AnythingOfType("*model.Agent")).Return(nil)
			}

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Set("store", mockStore)
			c.Set("user", tt.user)
			c.Request, _ = http.NewRequest(http.MethodPatch, "/", nil)

			output, err := PatchAgent(testCtx(c), &PatchAgentInput{
				AgentID: 42,
				Body:    PatchAgentBody{Name: "a", OrgIDs: tt.orgIDs},
			})
			if tt.wantErr != 0 {
				var humaErr huma.StatusError
				require.ErrorAs(t, err, &humaErr)
				assert.Equal(t, tt.wantErr, humaErr.GetStatus())
				return
			}
			require.NoError(t, err)
			if len(tt.want) == 0 {
				assert.Empty(t, output.Body.OrgIDs)
			} else {
				assert.Equal(t, tt.want, output.Body.OrgIDs)
			}
		})
	}
}

func TestPostAgentRejectsReservedCustomLabels(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name   string
		labels map[string]string
		reject bool
	}{
		{name: "no labels"},
		{name: "regular labels", labels: map[string]string{"tier": "heavy"}},
		{name: "reserved org-id", labels: map[string]string{"tier": "heavy", pipeline.LabelOrgID: "5"}, reject: true},
		{name: "reserved repo-full-name", labels: map[string]string{pipeline.LabelRepoFullName: "org/repo"}, reject: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockStore := store_mocks.NewMockStore(t)
			if !tt.reject {
				mockStore.On("AgentCreate", mock.Anything).Return(nil).Twice()
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set("store", mockStore)
			c.Set("user", &model.User{ID: 1, Admin: true})
			body := PostAgentBody{Name: "agent", CustomLabels: tt.labels}

			_, errGlobal := PostAgent(testCtx(c), &PostAgentInput{Body: body})
			_, errOrg := PostOrgAgent(testCtx(c), &PostOrgAgentInput{OrgID: 3, Body: body})
			for _, err := range []error{errGlobal, errOrg} {
				if !tt.reject {
					assert.NoError(t, err)
					continue
				}
				var se huma.StatusError
				require.True(t, errors.As(err, &se), "expected a huma status error, got %v", err)
				assert.Equal(t, http.StatusUnprocessableEntity, se.GetStatus())
			}
		})
	}
}

func TestAgentRestart(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newCtx := func(mockStore *store_mocks.MockStore) context.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)
		return testCtx(c)
	}

	t.Run("should request a restart and release the agent's polls", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1, RemoteUpdate: "restart"}, nil)
		mockStore.On("AgentSetRestartRequested", int64(1), true).Return(nil)
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("KickAgentWorkers", int64(1)).Return()
		server.Config.Services.Queue = mockQueue

		out, err := PostAgentRestart(newCtx(mockStore), &AgentRestartInput{AgentID: 1})

		assert.NoError(t, err)
		assert.True(t, out.Body.RestartRequested)
		mockStore.AssertCalled(t, "AgentSetRestartRequested", int64(1), true)
		mockQueue.AssertCalled(t, "KickAgentWorkers", int64(1))
	})

	t.Run("should refuse permanently retired agents", func(t *testing.T) {
		mockStore := store_mocks.NewMockStore(t)
		mockStore.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1, RemoteUpdate: "restart", Retired: true}, nil)
		_, err := PostAgentRestart(newCtx(mockStore), &AgentRestartInput{AgentID: 1})
		var humaErr huma.StatusError
		require.ErrorAs(t, err, &humaErr)
		assert.Equal(t, http.StatusConflict, humaErr.GetStatus())
		mockStore.AssertNotCalled(t, "AgentSetRestartRequested", mock.Anything, mock.Anything)
	})

	t.Run("should refuse agents that do not accept restart requests", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1}, nil)

		_, err := PostAgentRestart(newCtx(mockStore), &AgentRestartInput{AgentID: 1})

		var humaErr huma.StatusError
		if assert.ErrorAs(t, err, &humaErr) {
			assert.Equal(t, http.StatusConflict, humaErr.GetStatus())
		}
		mockStore.AssertNotCalled(t, "AgentSetRestartRequested", mock.Anything, mock.Anything)
	})

	t.Run("should follow the server default for agents that leave the mode unset", func(t *testing.T) {
		t.Cleanup(func() { server.Config.Agent.RestartByDefault = false })
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1, RemoteUpdate: "default"}, nil)
		mockStore.On("AgentSetRestartRequested", int64(1), true).Return(nil)
		mockQueue := new(queue_mocks.MockQueue)
		mockQueue.On("KickAgentWorkers", int64(1)).Return()
		server.Config.Services.Queue = mockQueue

		_, err := PostAgentRestart(newCtx(mockStore), &AgentRestartInput{AgentID: 1})
		var humaErr huma.StatusError
		require.ErrorAs(t, err, &humaErr)
		assert.Equal(t, http.StatusConflict, humaErr.GetStatus())

		server.Config.Agent.RestartByDefault = true
		out, err := PostAgentRestart(newCtx(mockStore), &AgentRestartInput{AgentID: 1})
		require.NoError(t, err)
		assert.True(t, out.Body.RestartRequested)
	})

	t.Run("should refuse agents that opted out even with a restart default", func(t *testing.T) {
		t.Cleanup(func() { server.Config.Agent.RestartByDefault = false })
		server.Config.Agent.RestartByDefault = true
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1, RemoteUpdate: "off"}, nil)

		_, err := PostAgentRestart(newCtx(mockStore), &AgentRestartInput{AgentID: 1})

		var humaErr huma.StatusError
		require.ErrorAs(t, err, &humaErr)
		assert.Equal(t, http.StatusConflict, humaErr.GetStatus())
		mockStore.AssertNotCalled(t, "AgentSetRestartRequested", mock.Anything, mock.Anything)
	})

	t.Run("should withdraw a request for any agent", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1, RestartRequested: true}, nil)
		mockStore.On("AgentSetRestartRequested", int64(1), false).Return(nil)

		out, err := DeleteAgentRestart(newCtx(mockStore), &AgentRestartInput{AgentID: 1})

		assert.NoError(t, err)
		assert.False(t, out.Body.RestartRequested)
	})

	t.Run("should queue every opted-in agent on another release", func(t *testing.T) {
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentList", mock.Anything).Return([]*model.Agent{
			{ID: 1, RemoteUpdate: "restart", Version: "0.0.1"},
			{ID: 2, RemoteUpdate: "restart", Version: version.String()},
			{ID: 3, Version: "0.0.1"},
			{ID: 4, RemoteUpdate: "restart", Version: "0.0.1", RestartRequested: true},
			{ID: 5, RemoteUpdate: "restart", Version: "0.0.1", RestartQueued: true},
			{ID: 6, RemoteUpdate: "restart", Version: "0.0.1", Retired: true},
			{ID: 7, RemoteUpdate: "default", Version: "0.0.1"},
			{ID: 8, RemoteUpdate: "off", Version: "0.0.1"},
		}, nil)
		mockStore.On("AgentQueueRestart", int64(1)).Return(nil)

		out, err := PostAgentRestarts(newCtx(mockStore), nil)

		assert.NoError(t, err)
		assert.Equal(t, 1, out.Body.Queued)
		mockStore.AssertNumberOfCalls(t, "AgentQueueRestart", 1)
	})

	t.Run("should also queue agents following a restart default", func(t *testing.T) {
		t.Cleanup(func() { server.Config.Agent.RestartByDefault = false })
		server.Config.Agent.RestartByDefault = true
		mockStore := new(store_mocks.MockStore)
		mockStore.On("AgentList", mock.Anything).Return([]*model.Agent{
			{ID: 1, RemoteUpdate: "default", Version: "0.0.1"},
			{ID: 2, RemoteUpdate: "off", Version: "0.0.1"},
			{ID: 3, Version: "0.0.1"},
		}, nil)
		mockStore.On("AgentQueueRestart", int64(1)).Return(nil)

		out, err := PostAgentRestarts(newCtx(mockStore), nil)

		assert.NoError(t, err)
		assert.Equal(t, 1, out.Body.Queued)
		mockStore.AssertNumberOfCalls(t, "AgentQueueRestart", 1)
	})
}

func TestGetAgentHostCapacityWarning(t *testing.T) {
	gin.SetMode(gin.TestMode)

	grouped := &model.Agent{ID: 1, OwnerID: 1, HostGroup: "box", HostMachine: "m1", LastContact: 1, ProtocolVersion: 22}
	tests := []struct {
		name  string
		agent *model.Agent
		want  string
	}{
		{
			name:  "agent of another owner that does not see the host file",
			agent: &model.Agent{ID: 2, OwnerID: 2, HostMachine: "m1", LastContact: 1, ProtocolVersion: 22},
			want:  model.HostCapacityFileNotVisible,
		},
		{
			name:  "agent too old to report host capacities",
			agent: &model.Agent{ID: 2, OwnerID: 1, LastContact: 1, ProtocolVersion: 21},
			want:  model.HostCapacityNotReported,
		},
		{
			name:  "agent on another machine",
			agent: &model.Agent{ID: 2, OwnerID: 1, HostMachine: "m2", LastContact: 1, ProtocolVersion: 22},
			want:  "",
		},
		{
			name:  "agent in the group",
			agent: grouped,
			want:  "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockStore := new(store_mocks.MockStore)
			mockStore.On("AgentFind", tt.agent.ID).Return(tt.agent, nil)
			mockStore.On("AgentList", mock.Anything).Return([]*model.Agent{grouped, tt.agent}, nil)
			mockQueue := new(queue_mocks.MockQueue)
			mockQueue.On("Info", mock.Anything).Return(queue.InfoT{})
			server.Config.Services.Queue = mockQueue

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Set("store", mockStore)
			c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)

			output, err := GetAgent(testCtx(c), &GetAgentInput{AgentID: tt.agent.ID})
			require.NoError(t, err)
			assert.Equal(t, tt.want, output.Body.HostCapacityWarning)
		})
	}
}

func TestGetAgentHostSummary(t *testing.T) {
	gin.SetMode(gin.TestMode)

	grouped := &model.Agent{ID: 1, OwnerID: 1, HostGroup: "box", HostMachine: "m1", HostBudgetMem: 8 << 30, WorkflowMem: 2 << 30}
	blind := &model.Agent{ID: 2, OwnerID: 1, HostMachine: "m1"}
	alone := &model.Agent{ID: 3, OwnerID: 1, HostMachine: "m2"}
	mockStore := new(store_mocks.MockStore)
	for _, a := range []*model.Agent{grouped, blind, alone} {
		mockStore.On("AgentFind", a.ID).Return(a, nil)
	}
	mockStore.On("AgentList", mock.Anything).Return([]*model.Agent{grouped, blind, alone}, nil)
	mockQueue := new(queue_mocks.MockQueue)
	mockQueue.On("Info", mock.Anything).Return(queue.InfoT{Running: []*model.Task{{AgentID: 1}, {AgentID: 2}}})
	server.Config.Services.Queue = mockQueue

	get := func(id int64) *model.AgentWithStats {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
		output, err := GetAgent(testCtx(c), &GetAgentInput{AgentID: id})
		require.NoError(t, err)
		return output.Body
	}

	host := get(1).Host
	require.NotNil(t, host)
	assert.Equal(t, int64(8<<30), host.BudgetMem)
	assert.Equal(t, int64(4<<30), host.UsedMem, "the blind agent's workflow counts at the group's reservation")
	assert.Equal(t, 2, host.Workflows)
	assert.Equal(t, 2, host.Agents)
	assert.Len(t, host.ID, 16)
	assert.NotContains(t, host.ID, "m1", "the machine id stays out of the response")

	assert.Equal(t, host, get(2).Host, "an agent that does not see the host file shows its machine's host")
	assert.Nil(t, get(3).Host, "an agent without a host group has no host")
}

func TestGetAgentHosts(t *testing.T) {
	gin.SetMode(gin.TestMode)

	blind := &model.Agent{ID: 1, OwnerID: 1, HostMachine: "m1"}
	b2 := &model.Agent{ID: 2, OwnerID: 1, HostGroup: "box", HostMachine: "m1", HostBudgetMem: 8 << 30, WorkflowMem: 2 << 30}
	a := &model.Agent{ID: 3, OwnerID: 1, HostGroup: "alpha", HostMachine: "m2", HostBudgetMem: 8 << 30, WorkflowMem: 4 << 30}
	alone := &model.Agent{ID: 4, OwnerID: 1}
	all := []*model.Agent{blind, b2, a, alone}

	mockStore := new(store_mocks.MockStore)
	mockStore.On("AgentList", mock.MatchedBy(func(o *model.AgentListOptions) bool { return o.Search == "" })).Return(all, nil)
	mockStore.On("AgentList", mock.MatchedBy(func(o *model.AgentListOptions) bool { return o.Search == "box" })).Return([]*model.Agent{b2}, nil)
	mockQueue := new(queue_mocks.MockQueue)
	mockQueue.On("Info", mock.Anything).Return(queue.InfoT{Running: []*model.Task{{AgentID: 3}}})
	server.Config.Services.Queue = mockQueue

	get := func(search string) model.AgentHosts {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", mockStore)
		c.Request, _ = http.NewRequest(http.MethodGet, "/", nil)
		output, err := GetAgentHosts(testCtx(c), &GetAgentHostsInput{Search: search})
		require.NoError(t, err)
		return output.Body
	}

	body := get("")
	require.Len(t, body.Hosts, 2)
	assert.Equal(t, "alpha", body.Hosts[0].Name, "hosts are sorted by name")
	assert.Equal(t, int64(4<<30), body.Hosts[0].UsedMem)
	assert.Equal(t, "box", body.Hosts[1].Name, "the name comes from an agent that sees the host file")
	assert.Equal(t, []int64{1, 2}, agentIDs(body.Hosts[1].Members), "the blind agent is listed with its machine's host")
	assert.Equal(t, []int64{4}, agentIDs(body.Unshared))

	filtered := get("box")
	require.Len(t, filtered.Hosts, 1)
	assert.Equal(t, 2, filtered.Hosts[0].Agents, "the usage still counts the agents filtered out")
	assert.Empty(t, filtered.Unshared)
}

func agentIDs(agents []model.AgentWithStats) []int64 {
	ids := make([]int64, 0, len(agents))
	for _, a := range agents {
		ids = append(ids, a.ID)
	}
	return ids
}
