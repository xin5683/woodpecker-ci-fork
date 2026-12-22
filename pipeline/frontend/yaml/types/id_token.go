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
	"fmt"
	"regexp"
	"strings"
)

// IDTokensKey is the step key that requests OIDC ID tokens.
const IDTokensKey = "id_tokens"

// MaxIDTokenAudiences caps the audiences of one ID token.
const MaxIDTokenAudiences = 5

var idTokenNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate checks the name of the environment variable an ID token is
// written to and the token's audiences.
func (t IDToken) Validate(name string) error {
	if !idTokenNamePattern.MatchString(name) {
		return fmt.Errorf("`%s` name %q is not a valid environment variable name", IDTokensKey, name)
	}
	if strings.HasPrefix(strings.ToUpper(name), "CI_") {
		return fmt.Errorf("`%s` name %q must not start with CI_, which Crow reserves", IDTokensKey, name)
	}
	if len(t.Aud) == 0 {
		return fmt.Errorf("`%s.%s` needs an `aud`", IDTokensKey, name)
	}
	if len(t.Aud) > MaxIDTokenAudiences {
		return fmt.Errorf("`%s.%s` has %d audiences, at most %d are allowed", IDTokensKey, name, len(t.Aud), MaxIDTokenAudiences)
	}
	for _, aud := range t.Aud {
		if strings.TrimSpace(aud) == "" {
			return fmt.Errorf("`%s.%s` has an empty audience", IDTokensKey, name)
		}
	}
	return nil
}
