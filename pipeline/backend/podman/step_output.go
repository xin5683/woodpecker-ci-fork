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

package podman

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"go.podman.io/podman/v6/pkg/bindings/containers"

	"codefloe.com/crowci/crow/v7/pipeline/backend/common"
	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// StepOutputPath implements backend.StepOutputCollector. Outputs are written
// to a file in the container's own filesystem, which outlives the step
// process until the container is removed. Only Linux is supported.
func (e *podman) StepOutputPath(step *backend.Step, _ string) string {
	if e.osType != "" && e.osType != "linux" {
		return ""
	}
	if !step.CollectOutputs {
		return common.NullDevice
	}
	return common.StepOutputPath
}

// createStepOutput creates the empty, world-writable $CI_STEP_OUTPUT file in
// a container that was created but not started yet.
func (e *podman) createStepOutput(containerID string) error {
	archive, err := common.StepOutputArchive()
	if err != nil {
		return err
	}
	copyIn, err := containers.CopyFromArchive(e.conn, containerID, "/", bytes.NewReader(archive))
	if err == nil {
		err = copyIn()
	}
	if err != nil {
		return fmt.Errorf("create step output: %w", err)
	}
	return nil
}

// ReadStepOutput implements backend.StepOutputCollector.
func (e *podman) ReadStepOutput(_ context.Context, step *backend.Step, _ string) ([]byte, error) {
	// The archive is buffered, so its size is capped to keep a step from
	// filling the agent's memory with a huge file.
	archive := &cappedBuffer{limit: maxStepOutputArchiveSize}
	//nolint:contextcheck // Podman SDK uses context embedded in connection
	copyOut, err := containers.CopyToArchive(e.conn, common.ToContainerName(step), common.StepOutputPath, archive)
	if err == nil {
		err = copyOut()
	}
	if archive.exceeded {
		return nil, fmt.Errorf("$%s is larger than the %d bytes allowed", backend.StepOutputEnv, backend.MaxStepOutputSize)
	}
	if err != nil {
		// The step removed the file.
		if isNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read step output: %w", err)
	}
	return common.ReadStepOutputArchive(&archive.buf)
}

// maxStepOutputArchiveSize leaves room for the tar headers and padding around
// an output file of the largest size allowed.
const maxStepOutputArchiveSize = backend.MaxStepOutputSize + 16*1024

// errArchiveTooLarge stops a copy that exceeds the limit of a cappedBuffer.
var errArchiveTooLarge = errors.New("archive too large")

// cappedBuffer is a buffer that refuses writes beyond its limit.
type cappedBuffer struct {
	buf      bytes.Buffer
	limit    int
	exceeded bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.limit {
		b.exceeded = true
		return 0, errArchiveTooLarge
	}
	return b.buf.Write(p)
}
