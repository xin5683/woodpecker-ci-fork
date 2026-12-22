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
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pubsub"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	manager_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	registry_credentials "codefloe.com/crowci/crow/v7/server/services/registry/credentials"
	registry_mocks "codefloe.com/crowci/crow/v7/server/services/registry/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

type fakeMinter struct {
	calls    int
	validity time.Duration
	err      error
}

func (f *fakeMinter) Credential(_ context.Context, reg *model.Registry, minValidity time.Duration) (registry_credentials.Credential, error) {
	f.calls++
	f.validity = minValidity
	if f.err != nil {
		return registry_credentials.Credential{}, f.err
	}
	return registry_credentials.Credential{Username: "AWS", Password: "token-for-" + reg.Address}, nil
}

func (f *fakeMinter) Verify(context.Context, *model.Registry) error { return f.err }

func registryTestWorkflow() *rpc.Workflow {
	return &rpc.Workflow{ID: "42", Timeout: 90, Config: &backend.Config{Stages: []*backend.Stage{
		{Steps: []*backend.Step{{Name: "clone", Type: backend.StepTypeClone}}},
		{Steps: []*backend.Step{
			{Name: "build", AuthConfig: backend.Auth{RegistryID: 7}},
			{Name: "test", AuthConfig: backend.Auth{RegistryID: 7}},
			{Name: "lint", AuthConfig: backend.Auth{Username: "crow", Password: "pat"}},
		}},
	}}}
}

func resolveRegistries(regs ...*model.Registry) registryResolver {
	return func(context.Context) (map[int64]*model.Registry, error) {
		byID := map[int64]*model.Registry{}
		for _, reg := range regs {
			byID[reg.ID] = reg
		}
		return byID, nil
	}
}

var ecrTestRegistry = &model.Registry{ID: 7, Type: model.RegistryTypeAWSECR, Address: "123456789012.dkr.ecr.eu-central-1.amazonaws.com"}

func TestInjectRegistryCredentials(t *testing.T) {
	minter := &fakeMinter{}
	workflow := registryTestWorkflow()
	require.NoError(t, injectRegistryCredentials(context.Background(), workflow, minter, resolveRegistries(ecrTestRegistry)))

	want := backend.Auth{Username: "AWS", Password: "token-for-" + ecrTestRegistry.Address}
	steps := workflow.Config.Stages[1].Steps
	assert.Equal(t, want, steps[0].AuthConfig, "the reference is replaced by the credential")
	assert.Equal(t, want, steps[1].AuthConfig)
	assert.Equal(t, backend.Auth{Username: "crow", Password: "pat"}, steps[2].AuthConfig, "static credentials are kept")
	assert.Equal(t, 1, minter.calls, "one credential per registry")
	assert.Equal(t, 90*time.Minute, minter.validity, "the credential must last the workflow timeout")

	require.Len(t, workflow.Config.Secrets, 1)
	assert.Equal(t, want.Password, workflow.Config.Secrets[0].Value, "the token is masked in logs")
}

func TestInjectRegistryCredentialsWithoutReferences(t *testing.T) {
	workflow := &rpc.Workflow{Config: &backend.Config{Stages: []*backend.Stage{{Steps: []*backend.Step{{Name: "build"}}}}}}
	resolve := func(context.Context) (map[int64]*model.Registry, error) {
		t.Fatal("registries are only listed when a step needs one")
		return nil, nil
	}
	require.NoError(t, injectRegistryCredentials(context.Background(), workflow, nil, resolve))
	require.NoError(t, injectRegistryCredentials(context.Background(), &rpc.Workflow{}, nil, resolve))
}

func TestInjectRegistryCredentialsFailures(t *testing.T) {
	t.Run("no minter", func(t *testing.T) {
		err := injectRegistryCredentials(context.Background(), registryTestWorkflow(), nil, resolveRegistries(ecrTestRegistry))
		assert.ErrorIs(t, err, errRegistryCredentialsUnavailable)
	})

	t.Run("registry removed", func(t *testing.T) {
		err := injectRegistryCredentials(context.Background(), registryTestWorkflow(), &fakeMinter{}, resolveRegistries())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "removed or changed")
	})

	t.Run("registry turned static", func(t *testing.T) {
		static := &model.Registry{ID: 7, Type: model.RegistryTypeStatic, Address: "ghcr.io"}
		err := injectRegistryCredentials(context.Background(), registryTestWorkflow(), &fakeMinter{}, resolveRegistries(static))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "removed or changed")
	})

	t.Run("mint fails", func(t *testing.T) {
		boom := errors.New("access denied")
		err := injectRegistryCredentials(context.Background(), registryTestWorkflow(), &fakeMinter{err: boom}, resolveRegistries(ecrTestRegistry))
		assert.ErrorIs(t, err, boom)
		assert.Contains(t, err.Error(), ecrTestRegistry.Address)
	})

	t.Run("listing fails", func(t *testing.T) {
		boom := errors.New("database down")
		resolve := func(context.Context) (map[int64]*model.Registry, error) { return nil, boom }
		assert.ErrorIs(t, injectRegistryCredentials(context.Background(), registryTestWorkflow(), &fakeMinter{}, resolve), boom)
	})
}

func TestInjectRegistryCredentialsSkipsFinishedAdoptedSteps(t *testing.T) {
	minter := &fakeMinter{}
	workflow := registryTestWorkflow()
	steps := workflow.Config.Stages[1].Steps
	steps[0].UUID, steps[1].UUID = "done", "pending"
	workflow.AdoptedSteps = map[string]rpc.AdoptedStep{"done": {Finished: true}, "pending": {}}

	require.NoError(t, injectRegistryCredentials(context.Background(), workflow, minter, resolveRegistries(ecrTestRegistry)))
	assert.Equal(t, backend.Auth{}, steps[0].AuthConfig, "a finished step gets no credential")
	assert.Equal(t, "AWS", steps[1].AuthConfig.Username)
	assert.Equal(t, 1, minter.calls)

	steps[1].AuthConfig = backend.Auth{RegistryID: 7}
	workflow.AdoptedSteps["pending"] = rpc.AdoptedStep{Finished: true}
	minter.calls = 0
	require.NoError(t, injectRegistryCredentials(context.Background(), workflow, minter, resolveRegistries(ecrTestRegistry)))
	assert.Zero(t, minter.calls, "nothing is minted when every referencing step finished")
}

func TestPublicRegistryCredentialError(t *testing.T) {
	err := injectRegistryCredentials(context.Background(), registryTestWorkflow(),
		&fakeMinter{err: errors.New("arn:aws:iam::123456789012:user/crow is not authorized")}, resolveRegistries(ecrTestRegistry))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "arn:aws:iam", "the full error is logged")
	public := publicRegistryCredentialError(err)
	assert.Contains(t, public, ecrTestRegistry.Address)
	assert.NotContains(t, public, "arn:aws:iam")
	assert.NotContains(t, publicRegistryCredentialError(errors.New("database down")), "database")
}

func TestInjectRegistryCredentialsDefaultValidity(t *testing.T) {
	minter := &fakeMinter{}
	workflow := registryTestWorkflow()
	workflow.Timeout = 0
	require.NoError(t, injectRegistryCredentials(context.Background(), workflow, minter, resolveRegistries(ecrTestRegistry)))
	assert.Equal(t, defaultRegistryCredentialValidity, minter.validity)
}

func setRegistryMinter(t *testing.T, minter registry_credentials.Minter) {
	t.Helper()
	previous := server.Config.Services.RegistryCredentials
	server.Config.Services.RegistryCredentials = minter
	t.Cleanup(func() { server.Config.Services.RegistryCredentials = previous })
}

func setRegistryManager(t *testing.T, repo *model.Repo, pipeline *model.Pipeline, regs ...*model.Registry) {
	t.Helper()
	regService := registry_mocks.NewMockService(t)
	regService.On("RegistryListPipeline", repo, pipeline).Return(regs, nil)
	mgr := manager_mocks.NewMockManager(t)
	mgr.On("RegistryServiceFromRepo", repo).Return(regService)
	previous := server.Config.Services.Manager
	server.Config.Services.Manager = mgr
	t.Cleanup(func() { server.Config.Services.Manager = previous })
}

func registryTask(t *testing.T) *model.Task {
	t.Helper()
	data, err := json.Marshal(&rpc.Workflow{ID: "42", Config: &backend.Config{Stages: []*backend.Stage{
		{Steps: []*backend.Step{{Name: "build", AuthConfig: backend.Auth{RegistryID: 7}}}},
	}}})
	require.NoError(t, err)
	return &model.Task{ID: "42", RepoID: 7, PipelineID: 8, Data: data, RunOn: []string{"success"}}
}

func TestNextMintsRegistryCredentials(t *testing.T) {
	setQuotaChecker(t, nil)
	minter := &fakeMinter{}
	setRegistryMinter(t, minter)
	repo := &model.Repo{ID: 7, FullName: "org/repo"}
	pl := &model.Pipeline{ID: 8, RepoID: 7}
	setRegistryManager(t, repo, pl, ecrTestRegistry)

	db := new(store_mocks.MockStore)
	q := new(queue_mocks.MockQueue)
	db.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1}, nil)
	db.On("GetRepo", int64(7)).Return(repo, nil)
	db.On("GetPipeline", int64(8)).Return(pl, nil)
	q.On("Poll", mock.Anything, int64(1), mock.Anything).Return(registryTask(t), nil)
	s := RPC{store: db, queue: q}

	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("agent_id", "1"))
	wf, err := s.Next(ctx, rpc.Filter{Labels: map[string]string{}})
	require.NoError(t, err)
	require.NotNil(t, wf)
	assert.Equal(t, backend.Auth{Username: "AWS", Password: "token-for-" + ecrTestRegistry.Address}, wf.Config.Stages[0].Steps[0].AuthConfig)
	db.AssertExpectations(t)
	q.AssertExpectations(t)
}

func TestNextFailsWorkflowWithoutRegistryCredentials(t *testing.T) {
	setQuotaChecker(t, nil)
	setRegistryMinter(t, &fakeMinter{err: errors.New("the security token included in the request is invalid")})
	repo := &model.Repo{ID: 7, FullName: "org/repo"}
	pl := &model.Pipeline{ID: 8, RepoID: 7, Status: model.StatusPending}
	setRegistryManager(t, repo, pl, ecrTestRegistry)

	db := new(store_mocks.MockStore)
	q := new(queue_mocks.MockQueue)
	workflow := &model.Workflow{ID: 42, PipelineID: 8, Name: "build", State: model.StatusPending}
	db.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1, LastWork: time.Now().Unix()}, nil)
	db.On("TaskGetAgentID", mock.Anything, int64(1)).Return(true, nil)
	db.On("WorkflowLoad", int64(42)).Return(workflow, nil)
	db.On("GetRepo", int64(7)).Return(repo, nil)
	db.On("GetPipeline", int64(8)).Return(pl, nil)
	db.On("StepListFromWorkflowFind", mock.Anything).Return([]*model.Step{}, nil)
	db.On("WorkflowUpdate", mock.Anything).Run(func(args mock.Arguments) {
		updated, ok := args.Get(0).(*model.Workflow)
		require.True(t, ok)
		*workflow = *updated
	}).Return(nil)
	db.On("WorkflowGetTree", mock.Anything).Return([]*model.Workflow{workflow}, nil)
	db.On("TaskListPending").Return([]*model.Task{}, nil)
	db.On("UpdatePipeline", mock.Anything).Return(nil)
	// Forge status delivery is outside this test.
	db.On("GetUser", int64(0)).Return((*model.User)(nil), errors.New("no forge user"))
	q.On("Poll", mock.Anything, int64(1), mock.Anything).Return(registryTask(t), nil).Once()
	q.On("Error", mock.Anything, "42", mock.Anything).Return(nil).Once()
	q.On("RunningCount", mock.Anything, int64(1)).Return(0, true)
	s := RPC{store: db, queue: q, pubsub: pubsub.New(), metrics: newTestGRPCMetrics()}

	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("agent_id", "1"))
	wf, err := s.Next(ctx, rpc.Filter{Labels: map[string]string{}})
	require.NoError(t, err)
	assert.Nil(t, wf, "the workflow is not handed out")
	assert.Equal(t, model.StatusFailure, workflow.State)
	assert.Contains(t, workflow.Error, "could not get registry credentials for "+ecrTestRegistry.Address)
	assert.NotContains(t, workflow.Error, "security token", "the provider's error stays in the server log")
	q.AssertExpectations(t)
}

func TestClaimTaskMintsRegistryCredentials(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "minted"},
		{name: "adopted without credentials", err: errors.New("provider unreachable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setRegistryMinter(t, &fakeMinter{err: tc.err})
			repo := &model.Repo{ID: 7, FullName: "org/repo"}
			pl := &model.Pipeline{ID: 8, RepoID: 7}
			setRegistryManager(t, repo, pl, ecrTestRegistry)

			db := new(store_mocks.MockStore)
			q := new(queue_mocks.MockQueue)
			task := registryTask(t)
			db.On("AgentFind", int64(1)).Return(&model.Agent{ID: 1}, nil)
			db.On("TaskAtomicClaim", "42", int64(1)).Return(task, nil)
			db.On("WorkflowLoad", int64(42)).Return(&model.Workflow{ID: 42, PipelineID: 8}, nil)
			db.On("StepListFromWorkflowFind", mock.Anything).Return([]*model.Step{}, nil)
			db.On("GetRepo", int64(7)).Return(repo, nil)
			db.On("GetPipeline", int64(8)).Return(pl, nil)
			q.On("Reclaim", mock.Anything, task).Return(nil)
			s := RPC{store: db, queue: q}

			ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("agent_id", "1"))
			wf, err := s.ClaimTask(ctx, "42")
			require.NoError(t, err)
			require.NotNil(t, wf, "the workflow is adopted either way")
			auth := wf.Config.Stages[0].Steps[0].AuthConfig
			if tc.err == nil {
				assert.Equal(t, "AWS", auth.Username)
			} else {
				assert.Empty(t, auth.Password)
			}
			q.AssertExpectations(t)
		})
	}
}
