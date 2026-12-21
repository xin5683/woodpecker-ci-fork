// Copyright 2022 Woodpecker Authors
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

package log

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/crow-go/crow"
	crow_mocks "codefloe.com/crowci/crow/v7/crow-go/crow/mocks"
)

func pipelineWithStep(state string) *crow.Pipeline {
	return &crow.Pipeline{Number: 5, Workflows: []*crow.Workflow{{Children: []*crow.Step{{ID: 7, State: state}}}}}
}

func entries(lines ...string) []*crow.LogEntry {
	out := make([]*crow.LogEntry, 0, len(lines))
	for i, l := range lines {
		out = append(out, &crow.LogEntry{Line: i, Data: []byte(l)})
	}
	return out
}

func TestFollowStepPrintsEachLineOnceUntilFinished(t *testing.T) {
	followPollInterval = time.Millisecond
	client := crow_mocks.NewMockClient(t)
	client.EXPECT().Pipeline(int64(1), int64(5)).Return(pipelineWithStep("pending"), nil).Once()
	client.EXPECT().Pipeline(int64(1), int64(5)).Return(pipelineWithStep("running"), nil).Twice()
	client.EXPECT().Pipeline(int64(1), int64(5)).Return(pipelineWithStep("success"), nil).Once()
	client.EXPECT().StepLogEntries(int64(1), int64(5), int64(7)).Return(entries("a"), nil).Once()
	client.EXPECT().StepLogEntries(int64(1), int64(5), int64(7)).Return(entries("a", "b"), nil).Once()
	client.EXPECT().StepLogEntries(int64(1), int64(5), int64(7)).Return(entries("a", "b", "c"), nil).Once()

	var out bytes.Buffer
	require.NoError(t, followStep(t.Context(), &out, client, 1, 5, 7))
	assert.Equal(t, "a\nb\nc\n", out.String())
}
