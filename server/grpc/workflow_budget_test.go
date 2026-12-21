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
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server/model"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

func budgetAgentContext(t *testing.T) (*store_mocks.MockStore, *queue_mocks.MockQueue, RPC) {
	t.Helper()
	setQuotaChecker(t, nil)
	db := store_mocks.NewMockStore(t)
	q := queue_mocks.NewMockQueue(t)
	db.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1, MaxLifetimeWorkflows: 1}, nil)
	return db, q, RPC{store: db, queue: q}
}

func pollAsAgent(t *testing.T, s RPC) (*rpc.Workflow, error) {
	t.Helper()
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("agent_id", "1"))
	return s.Next(ctx, rpc.Filter{Labels: map[string]string{}})
}

// A delivered workflow keeps its reservation.
func TestNextBudgetKeepsDeliveredReservation(t *testing.T) {
	db, q, s := budgetAgentContext(t)
	db.On("AgentReserveWorkflow", int64(1)).Return(true, nil).Once()
	data, err := json.Marshal(&rpc.Workflow{ID: "42"})
	require.NoError(t, err)
	q.On("Poll", mock.Anything, int64(1), mock.Anything).
		Return(&model.Task{ID: "42", Data: data, RunOn: []string{"success"}}, nil).Once()

	wf, err := pollAsAgent(t, s)
	require.NoError(t, err)
	require.NotNil(t, wf)
	assert.Equal(t, "42", wf.ID)
	db.AssertNotCalled(t, "AgentReleaseWorkflow", mock.Anything)
}

// A spent budget refuses the poll before the queue is asked for work, so a
// copied token cannot claim a workflow the worker was not issued for.
func TestNextBudgetSpentRefusesPoll(t *testing.T) {
	db, q, s := budgetAgentContext(t)
	db.On("AgentReserveWorkflow", int64(1)).Return(false, nil).Once()

	wf, err := pollAsAgent(t, s)
	assert.Nil(t, wf)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
	q.AssertNotCalled(t, "Poll", mock.Anything, mock.Anything, mock.Anything)
	db.AssertNotCalled(t, "AgentReleaseWorkflow", mock.Anything)
}

// A poll that ends without a workflow returns its reservation.
func TestNextBudgetReleasesUnusedReservation(t *testing.T) {
	db, q, s := budgetAgentContext(t)
	db.On("AgentReserveWorkflow", int64(1)).Return(true, nil).Once()
	db.On("AgentReleaseWorkflow", int64(1)).Return(nil).Once()
	q.On("Poll", mock.Anything, int64(1), mock.Anything).Return(nil, nil).Once()

	wf, err := pollAsAgent(t, s)
	require.NoError(t, err)
	assert.Nil(t, wf)
}

// Agents without a budget never touch the counter.
func TestNextWithoutBudgetSkipsReservation(t *testing.T) {
	setQuotaChecker(t, nil)
	db := store_mocks.NewMockStore(t)
	q := queue_mocks.NewMockQueue(t)
	db.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1}, nil)
	q.On("Poll", mock.Anything, int64(1), mock.Anything).Return(nil, nil).Once()

	_, err := pollAsAgent(t, RPC{store: db, queue: q})
	require.NoError(t, err)
	db.AssertNotCalled(t, "AgentReserveWorkflow", mock.Anything)
}
