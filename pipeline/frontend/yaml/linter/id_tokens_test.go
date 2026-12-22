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
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/errors"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/linter"
)

func TestLintIDTokens(t *testing.T) {
	cases := []struct {
		name     string
		yaml     string
		wantErrs []string
	}{
		{
			name: "string and list audiences",
			yaml: `
steps:
  deploy:
    image: alpine
    commands: [env]
    id_tokens:
      AWS_ID_TOKEN:
        aud: sts.amazonaws.com
      BAO_ID_TOKEN:
        aud: [https://bao.example.com, crow]
`,
		},
		{
			name: "plugin step",
			yaml: `
steps:
  push:
    image: my/plugin
    settings:
      repo: example
    id_tokens:
      REGISTRY_TOKEN:
        aud: registry
`,
		},
		{
			name: "missing audience",
			yaml: `
steps:
  deploy:
    image: alpine
    commands: [env]
    id_tokens:
      TOKEN: {}
`,
			wantErrs: []string{"needs an `aud`"},
		},
		{
			name: "too many audiences",
			yaml: `
steps:
  deploy:
    image: alpine
    commands: [env]
    id_tokens:
      TOKEN:
        aud: [a, b, c, d, e, f]
`,
			wantErrs: []string{"at most 5"},
		},
		{
			name: "reserved name",
			yaml: `
steps:
  deploy:
    image: alpine
    commands: [env]
    id_tokens:
      CI_TOKEN:
        aud: a
`,
			wantErrs: []string{"must not start with CI_"},
		},
		{
			name: "invalid name",
			yaml: `
steps:
  deploy:
    image: alpine
    commands: [env]
    id_tokens:
      my-token:
        aud: a
`,
			wantErrs: []string{"not a valid environment variable name"},
		},
		{
			name: "clash with environment",
			yaml: `
steps:
  deploy:
    image: alpine
    commands: [env]
    environment:
      TOKEN: x
    id_tokens:
      TOKEN:
        aud: a
`,
			wantErrs: []string{"set by `id_tokens` and by `environment`"},
		},
		{
			name: "service",
			yaml: `
services:
  db:
    image: postgres
    id_tokens:
      TOKEN:
        aud: a
steps:
  deploy:
    image: alpine
    commands: [env]
`,
			wantErrs: []string{"Only steps can use `id_tokens`."},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			conf, err := yaml.ParseString(c.yaml)
			require.NoError(t, err)
			lintErr := linter.New().Lint([]*linter.WorkflowConfig{{File: c.name, RawConfig: c.yaml, Workflow: conf}})

			var messages []string
			for _, pErr := range errors.GetPipelineErrors(lintErr) {
				if pErr.IsWarning {
					continue
				}
				if data, ok := pErr.Data.(*errors.LinterErrorData); !ok || !strings.Contains(data.Field, "id_tokens") {
					continue
				}
				messages = append(messages, pErr.Message)
			}
			if len(c.wantErrs) == 0 {
				assert.Empty(t, messages)
				return
			}
			for _, want := range c.wantErrs {
				assert.True(t, slices.ContainsFunc(messages, func(m string) bool { return strings.Contains(m, want) }), "want %q in %v", want, messages)
			}
		})
	}
}
