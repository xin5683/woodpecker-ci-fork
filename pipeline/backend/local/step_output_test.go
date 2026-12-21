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

package local

import (
	"context"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

func TestStepOutput(t *testing.T) {
	e := &local{tempDir: t.TempDir()}
	require.NoError(t, e.SetupWorkflow(context.Background(), &types.Config{}, "task-uuid"))
	state, err := e.getState("task-uuid")
	require.NoError(t, err)

	assert.Equal(t, os.DevNull, e.StepOutputPath(&types.Step{UUID: "other"}, "task-uuid"))

	step := &types.Step{UUID: "step-uuid", CollectOutputs: true}
	path := e.StepOutputPath(step, "task-uuid")
	assert.True(t, strings.HasPrefix(path, state.baseDir), "output file %q is not in the workflow directory %q", path, state.baseDir)

	// A step that did not write the file has no outputs.
	data, err := e.ReadStepOutput(context.Background(), step, "task-uuid")
	require.NoError(t, err)
	assert.Empty(t, data)

	require.NoError(t, os.WriteFile(path, []byte("tag=1.2.3\n"), 0o600))
	data, err = e.ReadStepOutput(context.Background(), step, "task-uuid")
	require.NoError(t, err)
	assert.Equal(t, "tag=1.2.3\n", string(data))
}

// A FIFO left in place of the file must not block the agent.
func TestStepOutputRejectsNonRegularFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no FIFOs on Windows")
	}
	e := &local{tempDir: t.TempDir()}
	require.NoError(t, e.SetupWorkflow(context.Background(), &types.Config{}, "task-uuid"))
	step := &types.Step{UUID: "step-uuid", CollectOutputs: true}
	require.NoError(t, syscall.Mkfifo(e.StepOutputPath(step, "task-uuid"), 0o600))

	_, err := e.ReadStepOutput(context.Background(), step, "task-uuid")
	require.ErrorContains(t, err, "not a regular file")
}
