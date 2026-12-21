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

package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// Outputs are not kept between runs, so rerunning a step that takes a value
// with `from_step` also reruns the step that provides it, and the step that
// one takes values from, but not the dependents of those steps.
func TestCollectRerunStepsKeepsOutputProducers(t *testing.T) {
	step := func(name string, deps []string, refs ...string) *backend_types.Step {
		s := &backend_types.Step{Name: name, Type: backend_types.StepTypeCommands, DependsOn: deps}
		for _, ref := range refs {
			if s.OutputRefs == nil {
				s.OutputRefs = map[string]backend_types.StepOutputRef{}
			}
			s.OutputRefs["V_"+ref] = backend_types.StepOutputRef{Step: ref, Key: "v"}
		}
		return s
	}
	cfg := &backend_types.Config{Stages: []*backend_types.Stage{
		{Steps: []*backend_types.Step{{Name: "clone", Type: backend_types.StepTypeClone}}},
		{Steps: []*backend_types.Step{step("base", []string{"clone"})}},
		{Steps: []*backend_types.Step{step("version", []string{"base"}, "base")}},
		{Steps: []*backend_types.Step{step("lint", []string{"version"})}},
		{Steps: []*backend_types.Step{step("publish", []string{"version"}, "version")}},
		{Steps: []*backend_types.Step{step("notify", []string{"publish"})}},
	}}

	keep := collectRerunSteps("publish", cfg)
	assert.Equal(t, map[string]bool{"clone": true, "base": true, "version": true, "publish": true, "notify": true}, keep)
}
