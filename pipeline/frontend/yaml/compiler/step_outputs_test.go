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

package compiler

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/backend/types"
	yaml_types "codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/types"
)

func TestCompilerStepOutputs(t *testing.T) {
	t.Parallel()

	conf := &yaml_types.Workflow{
		SkipClone: true,
		Steps: yaml_types.ContainerList{
			ContainerList: []*yaml_types.Container{
				{Name: "version", Image: "alpine", Commands: []string{`echo "tag=1" >> "$CI_STEP_OUTPUT"`}},
				{Name: "build", Image: "alpine", Commands: []string{"make"}},
				{
					Name:  "publish",
					Image: "my/plugin",
					Settings: map[string]any{
						"repo": "crow",
						"tags": map[string]any{"from_step": "version.tag"},
					},
				},
				{
					Name:        "notify",
					Image:       "alpine",
					Commands:    []string{"echo $TAG"},
					Environment: map[string]any{"TAG": map[string]any{"from_step": "version.tag"}},
				},
			},
		},
	}

	backConf, err := New().Compile(conf)
	require.NoError(t, err)

	steps := map[string]*types.Step{}
	for _, stage := range backConf.Stages {
		for _, step := range stage.Steps {
			steps[step.Name] = step
		}
	}

	assert.True(t, steps["version"].CollectOutputs)
	assert.False(t, steps["build"].CollectOutputs)
	assert.Empty(t, steps["build"].OutputRefs)

	ref := types.StepOutputRef{Step: "version", Key: "tag"}
	publish := steps["publish"]
	assert.Equal(t, map[string]types.StepOutputRef{"PLUGIN_TAGS": ref}, publish.OutputRefs)
	assert.Equal(t, "crow", publish.Environment["PLUGIN_REPO"])
	assert.NotContains(t, publish.Environment, "PLUGIN_TAGS")
	assert.Equal(t, map[string]types.StepOutputRef{"TAG": ref}, steps["notify"].OutputRefs)
}

func TestCompilerRejectsNestedStepOutputs(t *testing.T) {
	t.Parallel()

	conf := &yaml_types.Workflow{
		SkipClone: true,
		Steps: yaml_types.ContainerList{
			ContainerList: []*yaml_types.Container{
				{Name: "version", Image: "alpine", Commands: []string{"true"}},
				{
					Name:     "publish",
					Image:    "my/plugin",
					Settings: map[string]any{"tags": []any{map[string]any{"from_step": "version.tag"}}},
				},
			},
		},
	}

	_, err := New().Compile(conf)
	require.ErrorContains(t, err, "must be the whole value")
}

func TestCompilerRejectsStepOutputCollisions(t *testing.T) {
	t.Parallel()

	for name, settingsMap := range map[string]map[string]any{
		"secret": {
			"a-b": map[string]any{"from_step": "version.tag"},
			"a_b": map[string]any{"from_secret": "token"},
		},
		"plain value": {
			"a-b": map[string]any{"from_step": "version.tag"},
			"a_b": "literal",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			conf := &yaml_types.Workflow{
				SkipClone: true,
				Steps: yaml_types.ContainerList{
					ContainerList: []*yaml_types.Container{
						{Name: "version", Image: "alpine", Commands: []string{"true"}},
						{Name: "publish", Image: "my/plugin", Settings: settingsMap},
					},
				},
			}
			_, err := New(WithSecret(Secret{Name: "token", Value: "s3cr3t"})).Compile(conf)
			require.ErrorContains(t, err, "PLUGIN_A_B")
		})
	}
}

// A work step named like the clone step is renamed, so a reference to it
// resolves to the clone step, which does not provide outputs.
func TestCompilerOnlyWorkStepsProvideOutputs(t *testing.T) {
	t.Parallel()

	conf := &yaml_types.Workflow{
		Steps: yaml_types.ContainerList{
			ContainerList: []*yaml_types.Container{
				{
					Name:        "build",
					Image:       "alpine",
					Commands:    []string{"echo $TAG"},
					Environment: map[string]any{"TAG": map[string]any{"from_step": "clone.tag"}},
				},
			},
		},
	}
	backConf, err := New().Compile(conf)
	require.NoError(t, err)
	for _, stage := range backConf.Stages {
		for _, step := range stage.Steps {
			assert.False(t, step.CollectOutputs, "step %s", step.Name)
		}
	}
}
