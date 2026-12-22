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
	"fmt"
	"slices"

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	yaml_types "codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/types"
)

// idTokens checks the `id_tokens` of a step and returns the audiences of each
// requested token by the environment variable it is written to. The server
// mints the tokens when it hands the workflow to an agent.
func (c *Compiler) idTokens(
	container *yaml_types.Container,
	stepType backend_types.StepType,
	environment, secretMapping map[string]string,
	outputRefs map[string]backend_types.StepOutputRef,
) (map[string][]string, error) {
	if len(container.IDTokens) == 0 {
		return nil, nil
	}
	if stepType != backend_types.StepTypeCommands && stepType != backend_types.StepTypePlugin {
		return nil, fmt.Errorf("only steps can use `%s`", yaml_types.IDTokensKey)
	}

	tokens := make(map[string][]string, len(container.IDTokens))
	for name, token := range container.IDTokens {
		if err := token.Validate(name); err != nil {
			return nil, err
		}
		if _, ok := secretMapping[name]; ok {
			return nil, fmt.Errorf("%s is set by `%s` and by a secret", name, yaml_types.IDTokensKey)
		}
		if _, ok := outputRefs[name]; ok {
			return nil, fmt.Errorf("%s is set by `%s` and by a step output", name, yaml_types.IDTokensKey)
		}
		if _, isDefault := c.env[name]; !isDefault {
			if _, ok := environment[name]; ok {
				return nil, fmt.Errorf("%s is set by `%s` and by another setting or variable", name, yaml_types.IDTokensKey)
			}
		}
		tokens[name] = slices.Clone([]string(token.Aud))
	}
	return tokens, nil
}
