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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server/model"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

// An agent adopting a workflow after a restart learns which steps already
// finished, so it does not replay them.
func TestAdoptedStepsReportsFinishedSteps(t *testing.T) {
	store := store_mocks.NewMockStore(t)
	workflow := &model.Workflow{ID: 42}
	store.EXPECT().WorkflowLoad(int64(42)).Return(workflow, nil).Once()
	store.EXPECT().StepListFromWorkflowFind(workflow).Return([]*model.Step{
		{UUID: "clone", State: model.StatusSuccess, Finished: 10},
		{UUID: "lint", State: model.StatusFailure, ExitCode: 2, Finished: 20},
		{UUID: "oom", State: model.StatusFailure, ExitCode: 137, Error: "oom killed", Finished: 20},
		{UUID: "build", State: model.StatusRunning},
		{UUID: "deploy", State: model.StatusPending},
		{UUID: "notify", State: model.StatusSkipped},
	}, nil).Once()
	s := &RPC{store: store}

	steps, err := s.adoptedSteps("42")
	require.NoError(t, err)
	assert.Equal(t, map[string]rpc.AdoptedStep{
		"clone":  {Finished: true},
		"lint":   {Finished: true, Failed: true, ExitCode: 2},
		"oom":    {Finished: true, Failed: true, ExitCode: 137, Error: "oom killed"},
		"build":  {},
		"deploy": {},
		"notify": {},
	}, steps)
}
