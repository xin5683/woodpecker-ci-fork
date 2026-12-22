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

package linter

import (
	"errors"
	"fmt"
	"slices"

	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/types"
)

// lintIDTokens checks the `id_tokens` of a workflow: only steps may request
// tokens, and each needs a usable variable name and one to five audiences.
func (l *Linter) lintIDTokens(config *WorkflowConfig) error {
	var linterErr error

	for area, containers := range map[string][]*types.Container{
		"clone":    config.Workflow.Clone.ContainerList,
		"services": config.Workflow.Services.ContainerList,
	} {
		for _, c := range containers {
			if len(c.IDTokens) > 0 {
				linterErr = errors.Join(linterErr, newLinterError(
					fmt.Sprintf("Only steps can use `%s`.", types.IDTokensKey),
					config.File, fmt.Sprintf("%s.%s.%s", area, c.Name, types.IDTokensKey), false,
				))
			}
		}
	}

	for _, step := range config.Workflow.Steps.ContainerList {
		names := make([]string, 0, len(step.IDTokens))
		for name := range step.IDTokens {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			field := fmt.Sprintf("steps.%s.%s.%s", step.Name, types.IDTokensKey, name)
			if err := step.IDTokens[name].Validate(name); err != nil {
				linterErr = errors.Join(linterErr, newLinterError(err.Error(), config.File, field, false))
				continue
			}
			if _, ok := step.Environment[name]; ok {
				linterErr = errors.Join(linterErr, newLinterError(
					fmt.Sprintf("%s is set by `%s` and by `environment`.", name, types.IDTokensKey),
					config.File, field, false,
				))
			}
		}
	}

	return linterErr
}
