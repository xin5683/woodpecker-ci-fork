package api_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/api"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/queue"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

func TestGetQueueInfo(t *testing.T) {
	gin.SetMode(gin.TestMode)

	originalQueue := server.Config.Services.Queue
	originalThreshold := server.Config.Pipeline.QueueStuckThreshold
	t.Cleanup(func() {
		server.Config.Services.Queue = originalQueue
		server.Config.Pipeline.QueueStuckThreshold = originalThreshold
	})
	server.Config.Pipeline.QueueStuckThreshold = 0

	running := &model.Task{ID: "1", Name: "running", AgentID: 7, PipelineID: 10}
	gone := &model.Task{ID: "2", Name: "agent deleted", AgentID: 8, PipelineID: 10}
	busy := &model.Task{ID: "3", Name: "busy", PipelineID: 10, Labels: map[string]string{"platform": "linux/amd64"}}
	missing := &model.Task{ID: "4", Name: "missing label", PipelineID: 11, Labels: map[string]string{"gpu": "nvidia"}}
	orphan := &model.Task{ID: "5", Name: "orphan", PipelineID: 404, Labels: map[string]string{"platform": "linux/amd64"}}
	gated := &model.Task{ID: "6", Name: "gated", PipelineID: 11, RequiresApproval: true, ApprovalState: model.ApprovalPending}
	gatedLater := &model.Task{ID: "8", Name: "gate not reached yet", PipelineID: 11, RequiresApproval: true, Dependencies: []string{"1"}}
	canceled := &model.Task{ID: "7", Name: "canceled", AgentID: 7, PipelineID: 10, Canceled: 1}

	q := queue_mocks.NewMockQueue(t)
	q.On("Info", mock.Anything).Return(queue.InfoT{
		Pending:       []*model.Task{busy, missing, orphan},
		WaitingOnDeps: []*model.Task{gated, gatedLater},
		Running:       []*model.Task{running, gone, canceled},
	})
	server.Config.Services.Queue = q

	s := store_mocks.NewMockStore(t)
	s.On("AgentList", mock.Anything).Return([]*model.Agent{{
		ID: 7, Name: "linux-01", Platform: "linux/amd64", Capacity: 1, LastContact: time.Now().Unix(), WorkflowPollingHealthy: true,
	}}, nil).Once()
	s.On("AutoscalerList", mock.Anything).Return([]*model.Autoscaler{}, nil).Once()
	s.On("AgentFind", int64(8)).Return(nil, errors.New("not found")).Once()
	s.On("GetPipelinesByIDs", mock.MatchedBy(func(ids []int64) bool {
		return len(ids) == 3
	})).Return([]*model.Pipeline{{ID: 10, Number: 100, Created: 5}, {ID: 11, Number: 101}}, nil).Once()

	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Set("store", s)

	api.GetQueueInfo(context)
	require.Equal(t, http.StatusOK, response.Code)

	var info model.QueueInfo
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &info))

	require.Len(t, info.Pending, 3)
	require.Equal(t, model.PlacementAgentsBusy, info.Pending[0].Placement.Reason)
	require.Equal(t, int64(100), info.Pending[0].PipelineNumber)
	require.Equal(t, model.PlacementNoAgent, info.Pending[1].Placement.Reason)
	require.Equal(t, map[string]string{"gpu": "nvidia"}, info.Pending[1].Placement.MissingLabels)
	// A task whose pipeline is gone must not take the whole page down.
	require.Equal(t, int64(0), info.Pending[2].PipelineNumber)

	require.Len(t, info.WaitingOnDeps, 2)
	require.True(t, info.WaitingOnDeps[0].AwaitingApproval)
	require.Nil(t, info.WaitingOnDeps[0].Placement)
	// Nobody can approve a task whose dependencies have not finished yet.
	require.False(t, info.WaitingOnDeps[1].AwaitingApproval)

	// A canceled task stays in the database queue for a while, but not on the page.
	require.Len(t, info.Running, 2)
	require.Equal(t, 2, info.Stats.RunningCount)
	require.Equal(t, "agent-8 (deleted)", info.Running[1].AgentName)
	require.Equal(t, []model.QueueAgent{{
		ID: 7, Name: "linux-01", Running: 2, Capacity: 1, LastContact: info.Agents[0].LastContact, WorkflowPollingHealthy: true,
	}}, info.Agents)
}

func TestGetQueueHistory(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		query      string
		wantStatus int
	}{
		{name: "defaults to a day", wantStatus: http.StatusOK},
		{name: "takes a known period", query: "?hours=72", wantStatus: http.StatusOK},
		{name: "rejects other periods", query: "?hours=100000", wantStatus: http.StatusBadRequest},
		{name: "rejects text", query: "?hours=soon", wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := store_mocks.NewMockStore(t)
			if tt.wantStatus == http.StatusOK {
				s.On("QueueSampleList", mock.Anything).Return([]*model.QueueSample{}, nil).Once()
			}

			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Set("store", s)
			context.Request = httptest.NewRequest(http.MethodGet, "/api/v1/queue/history"+tt.query, nil)

			api.GetQueueHistory(context)

			require.Equal(t, tt.wantStatus, response.Code)
		})
	}
}

func TestCancelQueueTask(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		running    []*model.Task
		queueError error
		wantStatus int
	}{
		{
			name:       "cancels running task",
			running:    []*model.Task{{ID: "42"}},
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "rejects unknown task",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "reports queue error",
			running:    []*model.Task{{ID: "42"}},
			queueError: errors.New("cancel failed"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := queue_mocks.NewMockQueue(t)
			q.On("Info", mock.Anything).Return(queue.InfoT{Running: tt.running})
			if len(tt.running) > 0 {
				q.On("Error", mock.Anything, "42", queue.ErrCancel).Return(tt.queueError)
			}

			originalQueue := server.Config.Services.Queue
			server.Config.Services.Queue = q
			t.Cleanup(func() { server.Config.Services.Queue = originalQueue })

			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Params = gin.Params{{Key: "task_id", Value: "42"}}

			api.CancelQueueTask(context)
			context.Writer.WriteHeaderNow()

			require.Equal(t, tt.wantStatus, response.Code)
		})
	}
}

func TestCancelQueueTasksRejectsInvalidBodies(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tooMany := make([]string, 501)
	for i := range tooMany {
		tooMany[i] = strconv.Itoa(i)
	}
	tooManyBody, err := json.Marshal(model.QueueCancelTasksRequest{TaskIDs: tooMany})
	require.NoError(t, err)

	tests := []struct {
		name string
		body string
	}{
		{name: "malformed json", body: `{`},
		{name: "empty task list", body: `{"task_ids":[]}`},
		{name: "too many tasks", body: string(tooManyBody)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodPost, "/api/v1/queue/tasks/cancel", strings.NewReader(tt.body))

			api.CancelQueueTasks(context)

			require.Equal(t, http.StatusBadRequest, response.Code)
		})
	}
}
