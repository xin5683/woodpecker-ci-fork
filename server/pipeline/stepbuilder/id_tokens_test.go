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

package stepbuilder

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pipeline_errors "codefloe.com/crowci/crow/v7/pipeline/errors"
	"codefloe.com/crowci/crow/v7/server"
	forge_types "codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/idtoken"
)

// TestIDTokenWarnings changes server.Config, so it does not run in parallel.
func TestIDTokenWarnings(t *testing.T) {
	previous := server.Config.Services.IDToken
	t.Cleanup(func() { server.Config.Services.IDToken = previous })

	build := func(fromFork bool) []string {
		b := StepBuilder{
			Forge: getMockForge(),
			Repo:  &model.Repo{},
			Curr:  &model.Pipeline{Event: model.EventPull, FromFork: fromFork},
			Prev:  &model.Pipeline{},
			Netrc: &model.Netrc{},
			Yamls: []*forge_types.FileMeta{{Data: []byte(`
when:
  event: pull_request
steps:
  deploy:
    image: alpine
    commands: [env]
    id_tokens:
      TOKEN:
        aud: sts.amazonaws.com
`)}},
		}
		items, err := b.Build()
		require.Len(t, items, 1)
		var warnings []string
		for _, e := range pipeline_errors.GetPipelineErrors(err) {
			if e.IsWarning {
				warnings = append(warnings, e.Message)
			}
		}
		return warnings
	}

	server.Config.Services.IDToken = nil
	assert.Contains(t, build(false), "ID tokens are not enabled on this server, steps get no `id_tokens`")

	server.Config.Services.IDToken = &idtoken.Service{}
	assert.Contains(t, build(true), "pipelines from forks get no ID tokens, steps run without their `id_tokens`")
	for _, w := range build(false) {
		assert.NotContains(t, w, "ID tokens")
	}
}
