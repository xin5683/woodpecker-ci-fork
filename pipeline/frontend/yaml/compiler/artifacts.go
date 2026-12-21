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
	"encoding/json"
	"fmt"

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/metadata"
	yaml_types "codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/types"
	"codefloe.com/crowci/crow/v7/shared/cachekey"
)

// ArtifactUploadStepName names the step uploading the workflow's artifacts.
const ArtifactUploadStepName = "upload-artifacts"

// ArtifactSpec is one artifact as handed to the cache plugin in PLUGIN_ARTIFACTS.
type ArtifactSpec struct {
	Name          string   `json:"name"`
	Paths         []string `json:"paths"`
	RetentionDays int      `json:"retention_days"`
	// IfMissing is "warn" to upload a declaration with missing paths anyway.
	IfMissing string `json:"if_missing,omitempty"`
}

// artifactsEnabled reports whether the workflow gets an artifact step. Local
// runs have no server to upload to.
func (c *Compiler) artifactsEnabled(conf *yaml_types.Workflow) bool {
	return !c.local && c.cachePlugin != "" && c.maxArtifactRetention > 0 && len(conf.Artifacts) > 0
}

// artifactSpecs resolves the retention of the workflow's artifacts. A retention
// beyond the server's maximum is an error here rather than at the end of the
// run, and it is never shortened silently.
func (c *Compiler) artifactSpecs(conf *yaml_types.Workflow) ([]ArtifactSpec, error) {
	specs := make([]ArtifactSpec, 0, len(conf.Artifacts))
	for _, artifact := range conf.Artifacts {
		if artifact == nil {
			continue
		}
		days := artifact.RetentionDays
		if days == 0 {
			days = min(cachekey.DefaultArtifactRetentionDays, c.maxArtifactRetention)
		}
		if days > c.maxArtifactRetention {
			return nil, fmt.Errorf("artifact %q: retention_days %d exceeds the server's maximum of %d", artifact.Name, days, c.maxArtifactRetention)
		}
		specs = append(specs, ArtifactSpec{Name: artifact.Name, Paths: artifact.Paths, RetentionDays: days, IfMissing: string(artifact.IfMissing)})
	}
	return specs, nil
}

// artifactUploadStep creates the step uploading every artifact of the workflow.
// It runs the cache plugin, so it gets the workflow's cache token like any
// other cache step. Unlike those it also runs after a failed step, and its own
// failure fails the workflow: an artifact is a result of the run, not an
// optimization.
func (c *Compiler) artifactUploadStep(conf *yaml_types.Workflow) (*dagCompilerStep, error) {
	specs, err := c.artifactSpecs(conf)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(specs)
	if err != nil {
		return nil, err
	}
	container := &yaml_types.Container{
		Name:  ArtifactUploadStepName,
		Image: c.cachePlugin,
		Pull:  true,
		Environment: map[string]any{
			"PLUGIN_MODE":      "artifact",
			"PLUGIN_ARTIFACTS": string(encoded),
		},
	}
	step, err := c.createProcess(container, conf, backend_types.StepTypeCache)
	if err != nil {
		return nil, err
	}
	step.OnFailure = true
	step.Failure = metadata.FailureFail
	return &dagCompilerStep{step: step, position: cacheSavePosition, name: step.Name, role: roleCacheSave}, nil
}
