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
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// StepOutputPath implements types.StepOutputCollector. The file lives in the
// workflow's own directory, next to its workspace.
func (e *local) StepOutputPath(step *types.Step, taskUUID string) string {
	if !step.CollectOutputs {
		return os.DevNull
	}
	state, err := e.getState(taskUUID)
	if err != nil {
		return ""
	}
	return stepOutputFile(state, step)
}

// ReadStepOutput implements types.StepOutputCollector.
func (e *local) ReadStepOutput(_ context.Context, step *types.Step, taskUUID string) ([]byte, error) {
	state, err := e.getState(taskUUID)
	if err != nil {
		return nil, err
	}
	path := stepOutputFile(state, step)
	// Only a regular file is read: opening a FIFO the step left in its place
	// would block until something writes to it.
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("$%s is not a regular file", types.StepOutputEnv)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, types.MaxStepOutputSize+1))
}

func stepOutputFile(state *workflowState, step *types.Step) string {
	return filepath.Join(state.baseDir, "step-output-"+step.UUID)
}
