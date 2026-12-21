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

package docker

import (
	"bytes"
	"context"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	"codefloe.com/crowci/crow/v7/pipeline/backend/common"
	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// StepOutputPath implements backend.StepOutputCollector. Outputs are written
// to a file in the container's own filesystem, which outlives the step
// process until the container is removed. Windows containers are not
// supported.
func (e *docker) StepOutputPath(step *backend.Step, _ string) string {
	if e.info.OSType == "windows" {
		if step.CollectOutputs {
			return ""
		}
		return "NUL"
	}
	if !step.CollectOutputs {
		return common.NullDevice
	}
	return common.StepOutputPath
}

// createStepOutput creates the empty, world-writable $CI_STEP_OUTPUT file in
// a container that was created but not started yet.
func (e *docker) createStepOutput(ctx context.Context, containerName string) error {
	archive, err := common.StepOutputArchive()
	if err != nil {
		return err
	}
	_, err = e.client.CopyToContainer(ctx, containerName, client.CopyToContainerOptions{
		DestinationPath: "/",
		Content:         bytes.NewReader(archive),
	})
	return wrapDaemonError("create step output", containerName, err)
}

// ReadStepOutput implements backend.StepOutputCollector.
func (e *docker) ReadStepOutput(ctx context.Context, step *backend.Step, _ string) ([]byte, error) {
	containerName := toContainerName(step)
	res, err := e.client.CopyFromContainer(ctx, containerName, client.CopyFromContainerOptions{SourcePath: common.StepOutputPath})
	if err != nil {
		// The step removed the file.
		if errdefs.IsNotFound(err) {
			return nil, nil
		}
		return nil, wrapDaemonError("read step output", containerName, err)
	}
	defer res.Content.Close()
	return common.ReadStepOutputArchive(res.Content)
}
