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

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/compiler/settings"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/types"
)

// lintStepOutputs checks the `from_step` references of a workflow: each one
// has to name a step that the referencing step waits for, since the value is
// only known once that step finished.
func (l *Linter) lintStepOutputs(config *WorkflowConfig) error {
	var linterErr error

	for area, containers := range map[string][]*types.Container{
		"clone":    config.Workflow.Clone.ContainerList,
		"services": config.Workflow.Services.ContainerList,
	} {
		for _, c := range containers {
			if refs, _ := stepOutputRefs(c); len(refs) > 0 {
				linterErr = errors.Join(linterErr, newLinterError(
					fmt.Sprintf("Only steps can use `%s`.", settings.FromStepKey),
					config.File, fmt.Sprintf("%s.%s", area, c.Name), false,
				))
			}
		}
	}

	steps := config.Workflow.Steps.ContainerList
	byName := make(map[string]*types.Container, len(steps))
	position := make(map[string]int, len(steps))
	for i, step := range steps {
		if _, ok := byName[step.Name]; !ok {
			byName[step.Name] = step
			position[step.Name] = i
		}
	}
	// As soon as one step sets `depends_on` a workflow is a graph, and steps
	// only wait for what they list. Otherwise every step waits for the one
	// above it.
	isGraph := slices.ContainsFunc(steps, func(step *types.Container) bool { return step.DependsOn != nil })

	for i, step := range steps {
		refs, err := stepOutputRefs(step)
		if err != nil {
			linterErr = errors.Join(linterErr, newLinterError(err.Error(), config.File, fmt.Sprintf("steps.%s", step.Name), false))
			continue
		}
		for _, r := range refs {
			ref := r.ref
			field := fmt.Sprintf("steps.%s.%s", step.Name, r.field)
			producer, ok := byName[ref.Step]
			switch {
			case !ok:
				linterErr = errors.Join(linterErr, newLinterError(
					fmt.Sprintf("`%s: %s` references a step that does not exist. Double-check for typos.", settings.FromStepKey, ref),
					config.File, field, false,
				))
			case producer == step:
				linterErr = errors.Join(linterErr, newLinterError(
					fmt.Sprintf("`%s: %s` references the step itself. A step can only use outputs of steps that finished before it.", settings.FromStepKey, ref),
					config.File, field, false,
				))
			case producer.Detached:
				linterErr = errors.Join(linterErr, newLinterError(
					fmt.Sprintf("`%s: %s` references a detached step, which does not provide outputs.", settings.FromStepKey, ref),
					config.File, field, false,
				))
			case isGraph && !dependsOnTransitively(step, ref.Step, byName):
				linterErr = errors.Join(linterErr, newLinterError(
					fmt.Sprintf("`%s: %s` references a step this step does not wait for. Add `%s` to its `depends_on`.", settings.FromStepKey, ref, ref.Step),
					config.File, field, false,
				))
			case !isGraph && position[ref.Step] > i:
				linterErr = errors.Join(linterErr, newLinterError(
					fmt.Sprintf("`%s: %s` references a step that runs after this one. Move this step below `%s`.", settings.FromStepKey, ref, ref.Step),
					config.File, field, false,
				))
			default:
				if m, undeclared := l.undeclaredOutput(producer, ref.Key); undeclared {
					linterErr = errors.Join(linterErr, newLinterError(
						fmt.Sprintf("`%s: %s` names an output the `%s` plugin does not declare. Double-check for typos.", settings.FromStepKey, ref, m.Name),
						config.File, field, true,
					))
				}
			}
		}
	}

	return linterErr
}

// fieldStepOutputRef is a step output reference and the field that holds it.
type fieldStepOutputRef struct {
	field string
	ref   backend_types.StepOutputRef
}

// stepOutputRefs returns the step output references of a container.
func stepOutputRefs(c *types.Container) ([]fieldStepOutputRef, error) {
	var refs []fieldStepOutputRef
	for _, field := range []struct {
		name   string
		values map[string]any
		prefix string
		upper  bool
	}{
		{name: "settings", values: c.Settings, prefix: "PLUGIN_", upper: true},
		{name: "environment", values: c.Environment},
	} {
		_, fieldRefs, err := settings.StepOutputRefs(field.values, field.prefix, field.upper)
		if err != nil {
			return nil, fmt.Errorf("invalid `%s` in `%s`: %w", settings.FromStepKey, field.name, err)
		}
		for _, ref := range fieldRefs {
			refs = append(refs, fieldStepOutputRef{field: field.name, ref: ref})
		}
	}
	return refs, nil
}

// dependsOnTransitively reports whether step waits for the step named target,
// directly or through other steps.
func dependsOnTransitively(step *types.Container, target string, byName map[string]*types.Container) bool {
	seen := map[string]bool{}
	queue := step.DependsOn.Names()
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if name == target {
			return true
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		if dep, ok := byName[name]; ok {
			queue = append(queue, dep.DependsOn.Names()...)
		}
	}
	return false
}
