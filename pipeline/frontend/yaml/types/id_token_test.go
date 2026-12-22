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

package types

import (
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnmarshalIDTokens(t *testing.T) {
	var c Container
	require.NoError(t, yaml.Unmarshal([]byte(`
image: alpine
id_tokens:
  AWS_ID_TOKEN:
    aud: sts.amazonaws.com
  BAO_ID_TOKEN:
    aud: [https://bao.example.com, crow]
`), &c))
	assert.Equal(t, map[string]IDToken{
		"AWS_ID_TOKEN": {Aud: []string{"sts.amazonaws.com"}},
		"BAO_ID_TOKEN": {Aud: []string{"https://bao.example.com", "crow"}},
	}, c.IDTokens)
}

func TestIDTokenValidate(t *testing.T) {
	assert.NoError(t, IDToken{Aud: []string{"a"}}.Validate("AWS_TOKEN"))
	assert.NoError(t, IDToken{Aud: []string{"a", "b", "c", "d", "e"}}.Validate("_token1"))
	assert.ErrorContains(t, IDToken{Aud: []string{"a"}}.Validate("1TOKEN"), "not a valid environment variable name")
	assert.ErrorContains(t, IDToken{Aud: []string{"a"}}.Validate("ci_token"), "must not start with CI_")
	assert.ErrorContains(t, IDToken{}.Validate("TOKEN"), "needs an `aud`")
	assert.ErrorContains(t, IDToken{Aud: []string{" "}}.Validate("TOKEN"), "empty audience")
	assert.ErrorContains(t, IDToken{Aud: []string{"a", "b", "c", "d", "e", "f"}}.Validate("TOKEN"), "at most 5")
}
