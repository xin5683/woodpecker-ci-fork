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

package linter_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/errors"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/linter"
)

func TestLintStepOutputs(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "sequential producer above consumer",
			yaml: `
steps:
  version:
    image: alpine
    commands: [echo "tag=1" >> "$CI_STEP_OUTPUT"]
  publish:
    image: my/plugin
    settings:
      tags:
        from_step: version.tag
`,
		},
		{
			name: "transitive dependency",
			yaml: `
steps:
  version:
    image: alpine
    depends_on: []
    commands: [echo "tag=1" >> "$CI_STEP_OUTPUT"]
  build:
    image: alpine
    depends_on: [version]
    commands: [make]
  deploy:
    image: alpine
    depends_on: [build]
    environment:
      TAG:
        from_step: version.tag
    commands: [echo $TAG]
`,
		},
		{
			name: "unknown step",
			yaml: `
steps:
  publish:
    image: my/plugin
    settings:
      tags:
        from_step: versoin.tag
`,
			wantErr: "references a step that does not exist",
		},
		{
			name: "not a dependency",
			yaml: `
steps:
  version:
    image: alpine
    depends_on: []
    commands: [echo "tag=1" >> "$CI_STEP_OUTPUT"]
  publish:
    image: my/plugin
    depends_on: []
    settings:
      tags:
        from_step: version.tag
`,
			wantErr: "does not wait for",
		},
		{
			name: "sequential producer below consumer",
			yaml: `
steps:
  publish:
    image: my/plugin
    settings:
      tags:
        from_step: version.tag
  version:
    image: alpine
    commands: [echo "tag=1" >> "$CI_STEP_OUTPUT"]
`,
			wantErr: "runs after this one",
		},
		{
			name: "detached producer",
			yaml: `
steps:
  version:
    image: alpine
    detach: true
    commands: [echo "tag=1" >> "$CI_STEP_OUTPUT"]
  publish:
    image: my/plugin
    settings:
      tags:
        from_step: version.tag
`,
			wantErr: "detached step",
		},
		{
			name: "nested reference",
			yaml: `
steps:
  version:
    image: alpine
    commands: [echo "tag=1" >> "$CI_STEP_OUTPUT"]
  publish:
    image: my/plugin
    settings:
      tags:
        - from_step: version.tag
`,
			wantErr: "must be the whole value",
		},
		{
			name: "malformed reference",
			yaml: `
steps:
  version:
    image: alpine
    commands: [echo "tag=1" >> "$CI_STEP_OUTPUT"]
  publish:
    image: my/plugin
    settings:
      tags:
        from_step: version
`,
			wantErr: "must have the form",
		},
		{
			name: "service",
			yaml: `
services:
  db:
    image: postgres
    environment:
      TAG:
        from_step: version.tag
steps:
  version:
    image: alpine
    commands: [echo "tag=1" >> "$CI_STEP_OUTPUT"]
`,
			wantErr: "Only steps can use",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			conf, err := yaml.ParseString(c.yaml)
			require.NoError(t, err)
			lintErr := linter.New().Lint([]*linter.WorkflowConfig{{File: c.name, RawConfig: c.yaml, Workflow: conf}})

			var messages []string
			for _, pErr := range errors.GetPipelineErrors(lintErr) {
				if !pErr.IsWarning && (strings.Contains(pErr.Message, "from_step") || strings.Contains(pErr.Message, "Only steps")) {
					messages = append(messages, pErr.Message)
				}
			}
			if c.wantErr == "" {
				assert.Empty(t, messages)
				return
			}
			require.Len(t, messages, 1, "%v", messages)
			assert.Contains(t, messages[0], c.wantErr)
		})
	}
}
