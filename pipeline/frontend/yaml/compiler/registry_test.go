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

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	yaml_types "codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/types"
)

func TestCreateProcessRegistryAuth(t *testing.T) {
	c := New(WithRegistry(
		Registry{Hostname: "ghcr.io", Username: "crow", Password: "pat"},
		Registry{Hostname: "123456789012.dkr.ecr.eu-central-1.amazonaws.com", ID: 7, Dynamic: true},
	))

	tests := []struct {
		image string
		want  backend_types.Auth
	}{
		{image: "ghcr.io/crowci/app:1", want: backend_types.Auth{Username: "crow", Password: "pat"}},
		{image: "123456789012.dkr.ecr.eu-central-1.amazonaws.com/app:1", want: backend_types.Auth{RegistryID: 7}},
		{image: "alpine", want: backend_types.Auth{}},
	}
	for _, tt := range tests {
		t.Run(tt.image, func(t *testing.T) {
			step, err := c.createProcess(&yaml_types.Container{Name: "build", Image: tt.image, Commands: []string{"true"}}, &yaml_types.Workflow{}, backend_types.StepTypeCommands)
			require.NoError(t, err)
			assert.Equal(t, tt.want, step.AuthConfig)
		})
	}
}
