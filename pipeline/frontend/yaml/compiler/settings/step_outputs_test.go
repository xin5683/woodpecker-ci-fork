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

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

func TestParseStepOutputRef(t *testing.T) {
	tests := []struct {
		in      string
		want    backend_types.StepOutputRef
		wantErr bool
	}{
		{in: "version.tag", want: backend_types.StepOutputRef{Step: "version", Key: "tag"}},
		{in: "build v1.2.image_id", want: backend_types.StepOutputRef{Step: "build v1.2", Key: "image_id"}},
		{in: "version", wantErr: true},
		{in: ".tag", wantErr: true},
		{in: "version.", wantErr: true},
		{in: "version.my key", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseStepOutputRef(tt.in)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStepOutputRefs(t *testing.T) {
	rest, refs, err := StepOutputRefs(map[string]any{
		"repo":        "crow",
		"docker-tags": map[string]any{"from_step": "version.tag"},
		"password":    map[string]any{"from_secret": "pw"},
	}, "PLUGIN_", true)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"repo": "crow", "password": map[string]any{"from_secret": "pw"}}, rest)
	assert.Equal(t, map[string]backend_types.StepOutputRef{"PLUGIN_DOCKER_TAGS": {Step: "version", Key: "tag"}}, refs)

	for name, in := range map[string]map[string]any{
		"nested in list": {"tags": []any{map[string]any{"from_step": "version.tag"}}},
		"nested in map":  {"tags": map[string]any{"a": map[string]any{"from_step": "version.tag"}}},
		"extra keys":     {"tags": map[string]any{"from_step": "version.tag", "x": 1}},
		"not a string":   {"tags": map[string]any{"from_step": 1}},
		"reserved CI_":   {"CI_REPO_NAME": map[string]any{"from_step": "version.tag"}},
		"reserved DRONE": {"drone_branch": map[string]any{"from_step": "version.tag"}},
		"reserved HOME":  {"HOME": map[string]any{"from_step": "version.tag"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := StepOutputRefs(in, "", false)
			assert.Error(t, err)
		})
	}
}

// Plugin settings get the PLUGIN_ prefix, so their names are never reserved.
func TestStepOutputRefsPluginSettingNotReserved(t *testing.T) {
	_, refs, err := StepOutputRefs(map[string]any{"ci_token": map[string]any{"from_step": "version.tag"}}, "PLUGIN_", true)
	require.NoError(t, err)
	assert.Contains(t, refs, "PLUGIN_CI_TOKEN")
}
