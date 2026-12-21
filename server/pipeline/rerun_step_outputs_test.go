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

// A rerun step runs in a new workspace, so it keeps the steps it depends on,
// and through them the clone and cache restore steps, but not their other
// dependents. The cache save step stays as a dependent without pulling in
// every work step, and dependencies on removed steps are dropped (#1890).
func TestRerunStepKeepsUpstreamSteps(t *testing.T) {
	step := func(name string, typ backend_types.StepType, deps ...string) *backend_types.Step {
		return &backend_types.Step{Name: name, Type: typ, DependsOn: deps}
	}
	cmd := backend_types.StepTypeCommands
	cfg := &backend_types.Config{Stages: []*backend_types.Stage{
		{Steps: []*backend_types.Step{step("database", backend_types.StepTypeService)}},
		{Steps: []*backend_types.Step{step("clone", backend_types.StepTypeClone)}},
		{Steps: []*backend_types.Step{step("cache-restore", backend_types.StepTypeCache, "clone")}},
		{Steps: []*backend_types.Step{
			step("prepare", cmd, "clone", "cache-restore"),
			step("lint", cmd, "clone", "cache-restore"),
		}},
		{Steps: []*backend_types.Step{
			step("test", cmd, "prepare"),
			step("docs", cmd, "prepare"),
		}},
		{Steps: []*backend_types.Step{step("report", cmd, "test", "lint")}},
		{Steps: []*backend_types.Step{step("cache-save", backend_types.StepTypeCache, "prepare", "lint", "test", "docs", "report")}},
	}}

	keep := collectRerunSteps("test", cfg)
	assert.Equal(t, map[string]bool{
		"database": true, "clone": true, "cache-restore": true, "prepare": true,
		"lint": true, "test": true, "report": true, "cache-save": true,
	}, keep)

	filterConfigInPlace(cfg, keep)
	deps := map[string][]string{}
	for _, stage := range cfg.Stages {
		for _, s := range stage.Steps {
			deps[s.Name] = s.DependsOn
		}
	}
	assert.NotContains(t, deps, "docs")
	assert.Equal(t, []string{"prepare"}, deps["test"])
	assert.Equal(t, []string{"clone", "cache-restore"}, deps["prepare"])
	assert.Equal(t, []string{"prepare", "lint", "test", "report"}, deps["cache-save"])
}

// Rerunning a step whose `depends_on` names only work steps keeps the chain
// back to the clone step, so it never starts before the workspace exists.
func TestRerunStepWaitsForClone(t *testing.T) {
	cfg := &backend_types.Config{Stages: []*backend_types.Stage{
		{Steps: []*backend_types.Step{{Name: "clone", Type: backend_types.StepTypeClone}}},
		{Steps: []*backend_types.Step{{Name: "prepare", Type: backend_types.StepTypeCommands, DependsOn: []string{"clone"}}}},
		{Steps: []*backend_types.Step{{Name: "test", Type: backend_types.StepTypeCommands, DependsOn: []string{"prepare"}}}},
	}}

	filterConfigInPlace(cfg, collectRerunSteps("test", cfg))

	var names []string
	for _, stage := range cfg.Stages {
		for _, s := range stage.Steps {
			names = append(names, s.Name)
		}
	}
	assert.Equal(t, []string{"clone", "prepare", "test"}, names)
}
