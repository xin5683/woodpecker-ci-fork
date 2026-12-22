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

package grpc

import (
	"fmt"
	"strconv"

	"github.com/rs/zerolog/log"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/idtoken"
)

// injectIDTokens mints the OIDC ID tokens the steps of a workflow requested
// with `id_tokens` and writes each into the step's environment. Tokens are
// minted when an agent picks the workflow up, after any approval, so waiting
// in the queue does not shorten them. They are masked in logs like secrets.
// Pipelines from forks get none: fork code would otherwise hold a token
// whose subject names the base repository.
func (s *RPC) injectIDTokens(workflow *rpc.Workflow) error {
	if workflow.Config == nil {
		return nil
	}
	var steps []*backend.Step
	for _, stage := range workflow.Config.Stages {
		for _, step := range stage.Steps {
			if len(step.IDTokens) > 0 {
				steps = append(steps, step)
			}
		}
	}
	if len(steps) == 0 {
		return nil
	}

	issuer := server.Config.Services.IDToken
	if issuer == nil {
		// The pipeline carries a warning from when it was created.
		return nil
	}

	workflowID, err := strconv.ParseInt(workflow.ID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid workflow id %q: %w", workflow.ID, err)
	}
	wf, err := s.store.WorkflowLoad(workflowID)
	if err != nil {
		return fmt.Errorf("load workflow %d: %w", workflowID, err)
	}
	pipeline, err := s.store.GetPipeline(wf.PipelineID)
	if err != nil {
		return fmt.Errorf("load pipeline %d: %w", wf.PipelineID, err)
	}
	if pipeline.FromFork {
		log.Debug().Int64("pipeline_id", pipeline.ID).Msg("not issuing ID tokens to a pipeline from a fork")
		return nil
	}
	repo, err := s.store.GetRepo(pipeline.RepoID)
	if err != nil {
		return fmt.Errorf("load repo %d: %w", pipeline.RepoID, err)
	}
	var forge *model.Forge
	if forge, err = s.store.ForgeGet(repo.ForgeID); err != nil {
		return fmt.Errorf("load forge %d: %w", repo.ForgeID, err)
	}

	lifetime := issuer.Lifetime(workflow.Timeout)
	for _, step := range steps {
		claims := idtoken.ClaimsFor(server.Config.Server.Host, forge, repo, pipeline, wf.Name, step.Name)
		if step.Environment == nil {
			step.Environment = map[string]string{}
		}
		if step.SecretMapping == nil {
			step.SecretMapping = map[string]string{}
		}
		for name, audience := range step.IDTokens {
			token, err := issuer.Mint(repo.ForgeID, claims, audience, lifetime)
			if err != nil {
				return fmt.Errorf("mint ID token %s of step %s: %w", name, step.Name, err)
			}
			step.Environment[name] = token
			// The Kubernetes backend passes these through a Secret.
			step.SecretMapping[name] = token
			workflow.Config.Secrets = append(workflow.Config.Secrets, &backend.Secret{Name: name, Value: token})
		}
	}
	return nil
}
