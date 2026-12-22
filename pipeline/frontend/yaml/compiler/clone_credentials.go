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
	"errors"
	"maps"

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	pipeline_errors "codefloe.com/crowci/crow/v7/pipeline/errors"
	yaml_types "codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/types"
	"codefloe.com/crowci/crow/v7/shared/constant"
)

// ErrCloneCredentialsVolumes is returned when a trusted clone plugin of a
// repository without the `security` privilege mounts a volume.
var ErrCloneCredentialsVolumes = errors.New("a trusted clone plugin cannot use `volumes` or `temp_volumes` without the `security` privilege")

// injectCloneCredentials adds the Git credentials to a step that may have
// them: every step of a repository with the `security` privilege, and
// otherwise only a trusted clone plugin.
//
// A step that gets them only for being a trusted clone plugin keeps them in
// the plugin's own home. The pipeline can therefore neither move that home
// (constant.TrustedCloneLockedEnv) nor mount a volume into the step.
func (c *Compiler) injectCloneCredentials(container *yaml_types.Container, step *backend_types.Step) error {
	if c.securityTrustedPipeline {
		maps.Copy(step.Environment, c.cloneEnv)
		return nil
	}
	if !container.IsTrustedCloneImage(c.trustedClonePlugins) {
		return nil
	}

	if len(container.Volumes.Volumes) != 0 || len(container.TempVolumes.Volumes) != 0 {
		return pipeline_errors.NewCompilerError(ErrCloneCredentialsVolumes, c.file, container.Name)
	}

	for _, env := range constant.TrustedCloneLockedEnv {
		// The value can come from a plain setting, a secret or a step output.
		delete(step.Environment, env)
		delete(step.SecretMapping, env)
		delete(step.OutputRefs, env)
		// A value from the server's global environment is not the pipeline's.
		if value, ok := c.env[env]; ok {
			step.Environment[env] = value
		}
	}

	maps.Copy(step.Environment, c.cloneEnv)
	return nil
}
