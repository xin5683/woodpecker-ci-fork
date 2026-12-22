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

func TestCompilerIDTokens(t *testing.T) {
	t.Parallel()

	conf := &yaml_types.Workflow{
		SkipClone: true,
		Steps: yaml_types.ContainerList{
			ContainerList: []*yaml_types.Container{
				{
					Name: "deploy", Image: "alpine", Commands: []string{"env"},
					IDTokens: map[string]yaml_types.IDToken{
						"AWS_ID_TOKEN": {Aud: []string{"sts.amazonaws.com"}},
						"BAO_ID_TOKEN": {Aud: []string{"https://bao.example.com", "crow"}},
					},
				},
				{Name: "push", Image: "my/plugin", IDTokens: map[string]yaml_types.IDToken{"TOKEN": {Aud: []string{"registry"}}}},
				{Name: "test", Image: "alpine", Commands: []string{"make"}},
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
	assert.Equal(t, map[string][]string{
		"AWS_ID_TOKEN": {"sts.amazonaws.com"},
		"BAO_ID_TOKEN": {"https://bao.example.com", "crow"},
	}, steps["deploy"].IDTokens)
	assert.NotContains(t, steps["deploy"].Environment, "AWS_ID_TOKEN", "the server sets the value")
	assert.Equal(t, map[string][]string{"TOKEN": {"registry"}}, steps["push"].IDTokens)
	assert.Nil(t, steps["test"].IDTokens)
}

func TestCompilerRejectsIDTokens(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		conf    *yaml_types.Workflow
		wantErr string
	}{
		{
			name: "service",
			conf: &yaml_types.Workflow{
				SkipClone: true,
				Services: yaml_types.ContainerList{ContainerList: []*yaml_types.Container{
					{Name: "db", Image: "postgres", IDTokens: map[string]yaml_types.IDToken{"TOKEN": {Aud: []string{"a"}}}},
				}},
				Steps: yaml_types.ContainerList{ContainerList: []*yaml_types.Container{{Name: "test", Image: "alpine", Commands: []string{"make"}}}},
			},
			wantErr: "only steps can use `id_tokens`",
		},
		{
			name: "environment clash",
			conf: &yaml_types.Workflow{
				SkipClone: true,
				Steps: yaml_types.ContainerList{ContainerList: []*yaml_types.Container{{
					Name: "deploy", Image: "alpine", Commands: []string{"env"},
					Environment: map[string]any{"TOKEN": "x"},
					IDTokens:    map[string]yaml_types.IDToken{"TOKEN": {Aud: []string{"a"}}},
				}}},
			},
			wantErr: "TOKEN is set by `id_tokens` and by another setting or variable",
		},
		{
			name: "reserved name",
			conf: &yaml_types.Workflow{
				SkipClone: true,
				Steps: yaml_types.ContainerList{ContainerList: []*yaml_types.Container{{
					Name: "deploy", Image: "alpine", Commands: []string{"env"},
					IDTokens: map[string]yaml_types.IDToken{"CI_TOKEN": {Aud: []string{"a"}}},
				}}},
			},
			wantErr: "must not start with CI_",
		},
		{
			name: "no audience",
			conf: &yaml_types.Workflow{
				SkipClone: true,
				Steps: yaml_types.ContainerList{ContainerList: []*yaml_types.Container{{
					Name: "deploy", Image: "alpine", Commands: []string{"env"},
					IDTokens: map[string]yaml_types.IDToken{"TOKEN": {}},
				}}},
			},
			wantErr: "needs an `aud`",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := New().Compile(tc.conf)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}
