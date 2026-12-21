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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/errors"
)

func TestLintVariablesPatternValid(t *testing.T) {
	config := `
variables:
  VERSION:
    pattern: 'v\d+\.\d+\.\d+'
    default: v1.0.0
  ENV:
    pattern: '[a-z]+'
    options: [staging, production]
  PLAIN: value
` + cacheSteps
	assert.Empty(t, lintCache(t, config))
}

func TestLintVariablesPatternErrors(t *testing.T) {
	tests := []struct {
		name      string
		variables string
		field     string
		want      string
	}{
		{"invalid regex", "{ NAME: { pattern: '[a-' } }", "variables.NAME.pattern", `invalid pattern "[a-"`},
		{"unbalanced group", "{ NAME: { pattern: 'a)|(b' } }", "variables.NAME.pattern", `invalid pattern "a)|(b"`},
		{"default does not match", "{ NAME: { pattern: '[0-9]+', default: abc } }", "variables.NAME.default", `default "abc" does not match the pattern "[0-9]+"`},
		{"option does not match", "{ NAME: { pattern: '[a-z]+', options: [ok, NO] } }", "variables.NAME.options[1]", `option "NO" does not match the pattern "[a-z]+"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := lintCache(t, "variables: "+tt.variables+"\n"+cacheSteps)
			require.Len(t, errs, 1)
			assert.Contains(t, errs[0].Message, tt.want)
			assert.False(t, errs[0].IsWarning)
			data, ok := errs[0].Data.(*errors.LinterErrorData)
			require.True(t, ok)
			assert.Equal(t, tt.field, data.Field)
		})
	}
}
