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
	"maps"
	"slices"

	pipelineYaml "codefloe.com/crowci/crow/v7/pipeline/frontend/yaml"
)

// lintVariables checks the declared manual variables: a pattern has to be a
// valid regular expression, and a default or option has to match it.
func (l *Linter) lintVariables(config *WorkflowConfig) error {
	defs, err := pipelineYaml.ParseVariableDefsString(config.RawConfig)
	if err != nil {
		// The schema and parser checks report malformed YAML.
		return nil
	}

	var linterErr error
	for _, name := range slices.Sorted(maps.Keys(defs)) {
		def := defs[name]
		if def.Pattern == "" {
			continue
		}
		field := fmt.Sprintf("variables.%s.pattern", name)
		re, err := pipelineYaml.CompileVariablePattern(def.Pattern)
		if err != nil {
			linterErr = errors.Join(linterErr, newLinterError(err.Error(), config.File, field, false))
			continue
		}
		if def.Default != "" && !re.MatchString(def.Default) {
			linterErr = errors.Join(linterErr, newLinterError(
				fmt.Sprintf("default %q does not match the pattern %q", def.Default, def.Pattern),
				config.File, fmt.Sprintf("variables.%s.default", name), false))
		}
		for i, option := range def.Options {
			if !re.MatchString(option) {
				linterErr = errors.Join(linterErr, newLinterError(
					fmt.Sprintf("option %q does not match the pattern %q", option, def.Pattern),
					config.File, fmt.Sprintf("variables.%s.options[%d]", name, i), false))
			}
		}
	}
	return linterErr
}
