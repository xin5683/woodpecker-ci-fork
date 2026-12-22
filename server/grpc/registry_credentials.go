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
	"context"
	"errors"
	"fmt"
	"time"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	registry_credentials "codefloe.com/crowci/crow/v7/server/services/registry/credentials"
)

// defaultRegistryCredentialValidity is how long a credential must stay valid
// when the workflow has no timeout of its own.
const defaultRegistryCredentialValidity = time.Hour

var errRegistryCredentialsUnavailable = errors.New("registry credentials are not available on this server")

// registryCredentialError keeps the provider's error, which can name cloud
// accounts and roles, apart from the message a workflow shows.
type registryCredentialError struct {
	public string
	err    error
}

func (e *registryCredentialError) Error() string { return e.public + ": " + e.err.Error() }
func (e *registryCredentialError) Unwrap() error { return e.err }

// publicRegistryCredentialError returns the message for a workflow that ends
// without registry credentials. The provider's error goes to the server log
// only, because everyone who can see the pipeline sees the workflow error.
func publicRegistryCredentialError(err error) string {
	var rce *registryCredentialError
	if errors.As(err, &rce) {
		return rce.public + ", see the server log for the reason"
	}
	return "could not get registry credentials, see the server log for the reason"
}

// registryResolver returns the registries a workflow's repository can use, by
// ID, with their secrets decrypted.
type registryResolver func(ctx context.Context) (map[int64]*model.Registry, error)

// injectRegistryCredentials fills the pull credentials of steps that refer to
// a provider registry. Credentials are minted when an agent picks the
// workflow up rather than when the pipeline is compiled, so a workflow that
// waited in the queue still gets a fresh token and no token is stored with
// the task. The reference is cleared, and the password is masked in logs.
func injectRegistryCredentials(ctx context.Context, workflow *rpc.Workflow, minter registry_credentials.Minter, resolve registryResolver) error {
	if workflow.Config == nil {
		return nil
	}

	var steps []*backend.Step
	for _, stage := range workflow.Config.Stages {
		for _, step := range stage.Steps {
			if step.AuthConfig.RegistryID == 0 {
				continue
			}
			// A step that finished before an agent restart pulls nothing.
			if adopted, ok := workflow.AdoptedSteps[step.UUID]; ok && adopted.Finished {
				step.AuthConfig.RegistryID = 0
				continue
			}
			steps = append(steps, step)
		}
	}
	if len(steps) == 0 {
		return nil
	}
	if minter == nil {
		return errRegistryCredentialsUnavailable
	}

	registries, err := resolve(ctx)
	if err != nil {
		return fmt.Errorf("list registries: %w", err)
	}

	validity := defaultRegistryCredentialValidity
	if workflow.Timeout > 0 {
		validity = time.Duration(workflow.Timeout) * time.Minute
	}

	minted := map[int64]registry_credentials.Credential{}
	for _, step := range steps {
		id := step.AuthConfig.RegistryID
		cred, ok := minted[id]
		if !ok {
			reg, found := registries[id]
			if !found || !reg.EffectiveType().IsProvider() {
				return fmt.Errorf("registry credentials for step %q: the registry was removed or changed", step.Name)
			}
			cred, err = minter.Credential(ctx, reg, validity)
			if err != nil {
				return &registryCredentialError{
					public: fmt.Sprintf("could not get registry credentials for %s", reg.Address),
					err:    err,
				}
			}
			minted[id] = cred
			workflow.Config.Secrets = append(workflow.Config.Secrets, &backend.Secret{
				Name:  fmt.Sprintf("CI_REGISTRY_CREDENTIAL_%d", id),
				Value: cred.Password,
			})
		}
		step.AuthConfig = backend.Auth{Username: cred.Username, Password: cred.Password}
	}
	return nil
}

// resolveTaskRegistries returns a resolver for the registries of a task's
// repository, through the same service that compiled the pipeline.
func (s *RPC) resolveTaskRegistries(task *model.Task) registryResolver {
	return func(context.Context) (map[int64]*model.Registry, error) {
		repo, err := s.store.GetRepo(task.RepoID)
		if err != nil {
			return nil, err
		}
		pipeline, err := s.store.GetPipeline(task.PipelineID)
		if err != nil {
			return nil, err
		}
		regs, err := server.Config.Services.Manager.RegistryServiceFromRepo(repo).RegistryListPipeline(repo, pipeline)
		if err != nil {
			return nil, err
		}
		byID := make(map[int64]*model.Registry, len(regs))
		for _, reg := range regs {
			if reg.ID != 0 {
				byID[reg.ID] = reg
			}
		}
		return byID, nil
	}
}
