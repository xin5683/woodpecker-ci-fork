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

package api

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml"
)

func TestValidateManualVariables(t *testing.T) {
	allowed := map[string][]yaml.ManualVariable{
		"DEPLOY_ENV": {{Name: "DEPLOY_ENV", Options: []string{"staging", "prod"}, Required: true}},
		"NOTE":       {{Name: "NOTE"}},
	}

	assert.NoError(t, validateManualVariables(map[string]string{"DEPLOY_ENV": "prod"}, allowed))
	assert.NoError(t, validateManualVariables(map[string]string{"DEPLOY_ENV": "prod", "NOTE": "hi"}, allowed))
	assert.Error(t, validateManualVariables(map[string]string{"DEPLOY_ENV": "prod", "UNKNOWN": "x"}, allowed)) // unknown
	assert.Error(t, validateManualVariables(map[string]string{"DEPLOY_ENV": "qa"}, allowed))                   // bad option
	assert.Error(t, validateManualVariables(map[string]string{"NOTE": "hi"}, allowed))                         // missing required
	assert.Error(t, validateManualVariables(nil, allowed))                                                     // nil map, required missing
	assert.Error(t, validateManualVariables(map[string]string{}, allowed))                                     // empty map, required missing
}

func TestValidateManualVariablesPattern(t *testing.T) {
	allowed := map[string][]yaml.ManualVariable{
		"VERSION": {{Name: "VERSION", Pattern: `v\d+\.\d+\.\d+`}},
	}

	tests := []struct {
		name    string
		value   string
		wantErr string
	}{
		{name: "matching value", value: "v1.2.3"},
		{name: "empty value of an optional variable", value: ""},
		{name: "value that does not match", value: "1.2.3", wantErr: "does not match the pattern"},
		{name: "partial match is rejected", value: "v1.2.3-rc1", wantErr: "does not match the pattern"},
		{name: "match with a prefix is rejected", value: "release-v1.2.3", wantErr: "does not match the pattern"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateManualVariables(map[string]string{"VERSION": tt.value}, allowed)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestValidateManualVariablesInvalidPattern(t *testing.T) {
	allowed := map[string][]yaml.ManualVariable{
		"NAME": {{Name: "NAME", Pattern: `a)|(b`}},
	}
	assert.ErrorContains(t, validateManualVariables(map[string]string{"NAME": "a"}, allowed), "invalid pattern")
}

func TestValidateManualVariablesSeveralWorkflows(t *testing.T) {
	// Two selected workflows declare the same variable; the value has to
	// satisfy both declarations, and required in one makes it required.
	allowed := map[string][]yaml.ManualVariable{
		"TAG": {
			{Name: "TAG", Pattern: `[a-z0-9.-]+`},
			{Name: "TAG", Pattern: `v.*`, Required: true},
		},
	}

	assert.NoError(t, validateManualVariables(map[string]string{"TAG": "v1.0"}, allowed))
	assert.ErrorContains(t, validateManualVariables(map[string]string{"TAG": "1.0"}, allowed), `"v.*"`)
	assert.ErrorContains(t, validateManualVariables(map[string]string{"TAG": "vX"}, allowed), `"[a-z0-9.-]+"`)
	assert.ErrorContains(t, validateManualVariables(map[string]string{}, allowed), "is required")
}
