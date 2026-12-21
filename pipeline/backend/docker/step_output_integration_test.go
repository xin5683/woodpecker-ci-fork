//go:build integration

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
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// TestDockerStepOutput requires a running Linux Docker daemon.
func TestDockerStepOutput(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cl, err := client.New(client.FromEnv)
	require.NoError(t, err)
	defer cl.Close()
	info, err := cl.Info(ctx, client.InfoOptions{})
	require.NoError(t, err)
	if info.Info.OSType != "linux" {
		t.Skip("requires Linux containers")
	}
	e := &docker{client: cl, info: info.Info, config: config{workspaceInitImage: "alpine:3.23"}}
	id := uuid.NewString()
	name := "crow_" + id + "_default"
	step := &backend.Step{
		UUID: id, Name: "outputs", Image: "alpine:3.23", Pull: true, CollectOutputs: true,
		WorkspaceBase: "/workspace", WorkingDir: "/workspace/repo",
		Volumes:  []string{name + ":/workspace"},
		Networks: []backend.Conn{{Name: name, Aliases: []string{"outputs"}}},
		// A user other than root has to be able to write the file too.
		Commands: []string{`echo "tag=1.2.3" >> "$CI_STEP_OUTPUT"`, `su nobody -s /bin/sh -c 'echo "user=$(id -un)" >> "$CI_STEP_OUTPUT"'`},
	}
	step.Environment = map[string]string{backend.StepOutputEnv: e.StepOutputPath(step, id)}
	conf := &backend.Config{
		Volume: name, Network: name,
		Stages: []*backend.Stage{{Steps: []*backend.Step{step}}},
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cleanupCancel()
		assert.NoError(t, e.DestroyWorkflow(cleanupCtx, conf, id))
	}()
	require.NoError(t, e.SetupWorkflow(ctx, conf, id))
	require.NoError(t, e.StartStep(ctx, step, id))
	state, err := e.WaitStep(ctx, step, id)
	require.NoError(t, err)
	require.Equal(t, 0, state.ExitCode)

	data, err := e.ReadStepOutput(ctx, step, id)
	require.NoError(t, err)
	assert.Equal(t, "tag=1.2.3\nuser=nobody\n", string(data))
	require.NoError(t, e.DestroyStep(ctx, step, id))
}
