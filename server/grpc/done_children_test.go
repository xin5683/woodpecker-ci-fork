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
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server/logging"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

// Done finishes the steps that still run, such as a service, before it reads
// the workflow tree it publishes, so the UI sees them finish.
func TestRPC_Done_PublishesFinishedServiceStep(t *testing.T) {
	t.Parallel()

	const (
		agentID    int64 = 1
		workflowID int64 = 42
		pipelineID int64 = 8
		repoID     int64 = 7
	)
	agent := &model.Agent{ID: agentID, LastWork: time.Now().Unix()}
	repo := &model.Repo{ID: repoID, UserID: 3, FullName: "o/r"}
	pipeline := &model.Pipeline{ID: pipelineID, RepoID: repoID, Number: 5, Status: model.StatusRunning}
	build := &model.Step{ID: 9, PipelineID: pipelineID, State: model.StatusSuccess, Started: 10, Finished: 20}
	service := &model.Step{ID: 10, PipelineID: pipelineID, State: model.StatusRunning, Started: 10}
	workflow := &model.Workflow{ID: workflowID, PipelineID: pipelineID, Name: "build", State: model.StatusRunning, AgentID: agentID}
	// another workflow keeps the pipeline running
	other := &model.Workflow{ID: 43, PipelineID: pipelineID, Name: "lint", State: model.StatusRunning}

	var steps []*model.Step
	st := store_mocks.NewMockStore(t)
	st.EXPECT().WorkflowLoad(workflowID).Return(workflow, nil)
	st.EXPECT().StepListFromWorkflowFind(mock.Anything).Return([]*model.Step{build, service}, nil)
	st.EXPECT().GetPipeline(pipelineID).Return(pipeline, nil)
	st.EXPECT().GetRepo(repoID).Return(repo, nil)
	st.EXPECT().AgentFind(agentID).Return(agent, nil)
	st.EXPECT().TaskGetAgentID("42", agentID).Return(true, nil)
	st.EXPECT().WorkflowUpdate(mock.Anything).Return(nil)
	st.EXPECT().StepUpdate(mock.Anything).RunAndReturn(func(s *model.Step) error {
		steps = append(steps, s)
		return nil
	})
	st.EXPECT().WorkflowGetTree(mock.Anything).RunAndReturn(func(*model.Pipeline) ([]*model.Workflow, error) {
		// the tree is read from the store, which holds the steps updated so far
		children := []*model.Step{build, service}
		for _, s := range steps {
			if s.ID == service.ID {
				children = []*model.Step{build, s}
			}
		}
		return []*model.Workflow{
			{ID: workflowID, PipelineID: pipelineID, Name: "build", State: model.StatusSuccess, Children: children},
			other,
		}, nil
	})
	// the forge status update stops early without a repo owner
	st.EXPECT().GetUser(repo.UserID).Return(nil, errors.New("no owner"))

	q := queue_mocks.NewMockQueue(t)
	q.EXPECT().Done(mock.Anything, "42", mock.Anything).Return(nil)
	q.EXPECT().RunningCount(mock.Anything, mock.Anything).Return(0, true).Maybe()

	ps := &recordingPublisher{}
	s := &RPC{store: st, queue: q, pubsub: ps, logger: logging.New(), metrics: newTestGRPCMetrics()}
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("agent_id", "1"))
	require.NoError(t, s.Done(ctx, "42", rpc.WorkflowState{Started: 10, Finished: 20}))

	// the pipeline event comes first, the agent stats event after it
	require.NotEmpty(t, ps.messages)
	var event model.Event
	require.NoError(t, json.Unmarshal(ps.messages[0].Data, &event))
	require.Len(t, event.Pipeline.Workflows, 2)
	published := event.Pipeline.Workflows[0].Children
	require.Len(t, published, 2)
	assert.Equal(t, model.StatusSuccess, published[1].State)
	assert.Equal(t, int64(20), published[1].Finished)
}

// recordingPublisher keeps the messages published to it.
type recordingPublisher struct {
	messages []pubsub.Message
}

func (p *recordingPublisher) Publish(m pubsub.Message) { p.messages = append(p.messages, m) }

func (p *recordingPublisher) Subscribe(ctx context.Context, _ pubsub.Receiver) { <-ctx.Done() }
