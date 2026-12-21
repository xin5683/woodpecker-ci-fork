// Copyright 2026 Crow CI Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package mcp

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"codefloe.com/crowci/crow/v7/crow-go/crow"
	crow_mocks "codefloe.com/crowci/crow/v7/crow-go/crow/mocks"
)

func runningPipeline(state string) *crow.Pipeline {
	return &crow.Pipeline{
		Number: 12, Status: "running",
		Workflows: []*crow.Workflow{{
			Name: "build", State: "running",
			Children: []*crow.Step{
				{ID: 100, PID: 2, Name: "clone", State: "success"},
				{ID: 101, PID: 3, Name: "test", State: state, ExitCode: 2},
			},
		}},
	}
}

// numberedEntries returns n log entries numbered from 0, as the agent writes them.
func numberedEntries(n int) []*crow.LogEntry {
	out := make([]*crow.LogEntry, 0, n)
	for i := range n {
		out = append(out, &crow.LogEntry{Line: i, Data: []byte(fmt.Sprintf("line-%d", i))})
	}
	return out
}

func TestFollowStepLogsDefaultsToRunningStep(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	expectURLTarget(client)
	client.EXPECT().Pipeline(int64(3), int64(12)).Return(runningPipeline("running"), nil)
	client.EXPECT().StepLogEntries(int64(3), int64(12), int64(101)).Return(numberedEntries(3), nil)
	cs := connect(t, client, Options{})

	out, isErr := call(t, cs, "follow_step_logs", map[string]any{"url": testURL})
	assert.False(t, isErr, out)
	assert.Contains(t, out, "step build/test (running)")
	assert.Contains(t, out, "0: line-0\n")
	assert.Contains(t, out, "2: line-2\n")
	assert.Contains(t, out, "cursor: 3\n")
	assert.Contains(t, out, "cursor=3 and step=3")
}

func TestFollowStepLogsWaitsForNewLinesAfterCursor(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	expectURLTarget(client)
	client.EXPECT().Pipeline(int64(3), int64(12)).Return(runningPipeline("running"), nil)
	client.EXPECT().StepLogEntries(int64(3), int64(12), int64(101)).Return(numberedEntries(3), nil).Twice()
	client.EXPECT().StepLogEntries(int64(3), int64(12), int64(101)).Return(numberedEntries(5), nil).Once()
	cs := connect(t, client, Options{})

	out, isErr := call(t, cs, "follow_step_logs", map[string]any{"url": testURL, "step": "test", "cursor": 3})
	assert.False(t, isErr, out)
	assert.NotContains(t, out, "line-2\n")
	assert.Contains(t, out, "3: line-3\n")
	assert.Contains(t, out, "4: line-4\n")
	assert.Contains(t, out, "cursor: 5\n")
}

func TestFollowStepLogsReportsFinishedStep(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	expectURLTarget(client)
	client.EXPECT().Pipeline(int64(3), int64(12)).Return(runningPipeline("running"), nil).Once()
	client.EXPECT().Pipeline(int64(3), int64(12)).Return(runningPipeline("failure"), nil)
	client.EXPECT().StepLogEntries(int64(3), int64(12), int64(101)).Return(numberedEntries(2), nil)
	cs := connect(t, client, Options{})

	out, isErr := call(t, cs, "follow_step_logs", map[string]any{"url": testURL, "step": "3", "cursor": 2})
	assert.False(t, isErr, out)
	assert.Contains(t, out, "step finished: failure exit 2")
	assert.Contains(t, out, "cursor: 2\n")
	assert.NotContains(t, out, "call follow_step_logs again")
	assert.NotContains(t, out, "untrusted-log")
}

func TestFollowStepLogsTimeoutIsNotError(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	expectURLTarget(client)
	client.EXPECT().Pipeline(int64(3), int64(12)).Return(runningPipeline("running"), nil)
	client.EXPECT().StepLogEntries(int64(3), int64(12), int64(101)).Return(numberedEntries(2), nil)
	cs := connect(t, client, Options{PollInterval: 10 * time.Millisecond, MaxWait: 50 * time.Millisecond})

	out, isErr := call(t, cs, "follow_step_logs", map[string]any{"url": testURL, "step": "test", "cursor": 2})
	assert.False(t, isErr, out)
	assert.Contains(t, out, "no new output after 50ms; step is still running")
	assert.Contains(t, out, "cursor: 2\n")
}

func TestFollowStepLogsDoesNotFetchPendingLog(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	expectURLTarget(client)
	client.EXPECT().Pipeline(int64(3), int64(12)).Return(runningPipeline("pending"), nil).Once()
	client.EXPECT().Pipeline(int64(3), int64(12)).Return(runningPipeline("running"), nil)
	client.EXPECT().StepLogEntries(int64(3), int64(12), int64(101)).Return(numberedEntries(1), nil).Once()
	cs := connect(t, client, Options{})

	out, isErr := call(t, cs, "follow_step_logs", map[string]any{"url": testURL, "step": "test"})
	assert.False(t, isErr, out)
	assert.Contains(t, out, "0: line-0\n")
}

func TestFormatLogFromSkipsOldestBeyondLimit(t *testing.T) {
	out := FormatLogFrom("test", numberedEntries(10), 2, 3)
	assert.Contains(t, out, "skipped 5 older lines")
	assert.NotContains(t, out, "line-6\n")
	assert.Contains(t, out, "7: line-7\n")
	assert.Contains(t, out, "9: line-9\n")
}
