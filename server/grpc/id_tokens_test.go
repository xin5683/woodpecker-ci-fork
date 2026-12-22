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
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/idtoken"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

func idTokenTestWorkflow() *rpc.Workflow {
	return &rpc.Workflow{ID: "42", Timeout: 60, Config: &backend.Config{Stages: []*backend.Stage{
		{Steps: []*backend.Step{{Name: "clone", Type: backend.StepTypeClone}}},
		{Steps: []*backend.Step{{
			Name: "deploy", Type: backend.StepTypeCommands,
			Environment: map[string]string{"KEEP": "me"},
			IDTokens:    map[string][]string{"AWS_ID_TOKEN": {"sts.amazonaws.com"}, "BAO_ID_TOKEN": {"https://bao.example.com", "crow"}},
		}}},
		{Steps: []*backend.Step{{Name: "test", Type: backend.StepTypeCommands}}},
	}}}
}

// newIDTokenIssuer returns an issuer whose keys live in the mock store.
func newIDTokenIssuer(t *testing.T, s *store_mocks.MockStore) *idtoken.Service {
	t.Helper()
	var keys []*model.IDTokenKey
	s.On("DistributedLockAcquire", mock.Anything, mock.Anything, mock.Anything).Return(true, nil).Maybe()
	s.On("DistributedLockRelease", mock.Anything, mock.Anything).Return(nil).Maybe()
	s.EXPECT().IDTokenKeyCreate(mock.Anything).RunAndReturn(func(key *model.IDTokenKey) error {
		stored := *key
		keys = append(keys, &stored)
		return nil
	}).Maybe()
	s.On("IDTokenKeyList").Return(func() ([]*model.IDTokenKey, error) { return keys, nil }).Maybe()

	issuer := idtoken.New(s, idtoken.Config{Host: "https://ci.example.com", MaxLifetime: 2 * time.Hour, InstanceID: "test"})
	require.NoError(t, issuer.Maintain())
	return issuer
}

func tokenPayload(t *testing.T, token string) []byte {
	t.Helper()
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	return payload
}

func tokenClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	var claims map[string]any
	require.NoError(t, json.Unmarshal(tokenPayload(t, token), &claims))
	return claims
}

func TestInjectIDTokens(t *testing.T) {
	previousService, previousHost := server.Config.Services.IDToken, server.Config.Server.Host
	t.Cleanup(func() {
		server.Config.Services.IDToken, server.Config.Server.Host = previousService, previousHost
	})
	server.Config.Server.Host = "https://ci.example.com"

	s := store_mocks.NewMockStore(t)
	issuer := newIDTokenIssuer(t, s)

	pipeline := &model.Pipeline{ID: 9, RepoID: 5, Number: 412, Event: model.EventPush, Ref: "refs/heads/main", Branch: "main", Commit: "abc", Sender: "pat"}
	s.On("WorkflowLoad", int64(42)).Return(&model.Workflow{ID: 42, PipelineID: 9, Name: "release"}, nil).Maybe()
	s.On("GetPipeline", int64(9)).Return(pipeline, nil).Maybe()
	s.On("GetRepo", int64(5)).Return(&model.Repo{ID: 5, ForgeID: 2, Owner: "crowci", Name: "crow", FullName: "crowci/crow"}, nil).Maybe()
	s.On("ForgeGet", int64(2)).Return(&model.Forge{ID: 2, Type: model.ForgeTypeForgejo, URL: "https://codefloe.com"}, nil).Maybe()
	rpcServer := &RPC{store: s}

	t.Run("disabled", func(t *testing.T) {
		server.Config.Services.IDToken = nil
		workflow := idTokenTestWorkflow()
		require.NoError(t, rpcServer.injectIDTokens(workflow))
		assert.NotContains(t, workflow.Config.Stages[1].Steps[0].Environment, "AWS_ID_TOKEN")
		assert.Empty(t, workflow.Config.Secrets)
	})

	t.Run("enabled", func(t *testing.T) {
		server.Config.Services.IDToken = issuer
		workflow := idTokenTestWorkflow()
		require.NoError(t, rpcServer.injectIDTokens(workflow))

		deploy := workflow.Config.Stages[1].Steps[0]
		assert.Equal(t, "me", deploy.Environment["KEEP"])
		assert.Nil(t, workflow.Config.Stages[0].Steps[0].Environment, "clone steps get no token")
		assert.Nil(t, workflow.Config.Stages[2].Steps[0].Environment, "steps without id_tokens get none")

		aws := tokenClaims(t, deploy.Environment["AWS_ID_TOKEN"])
		assert.Equal(t, "https://ci.example.com/oidc/2", aws["iss"])
		assert.Equal(t, "repo:crowci/crow:ref:refs/heads/main", aws["sub"])
		assert.Equal(t, "sts.amazonaws.com", aws["aud"])
		assert.Equal(t, "release", aws["workflow"])
		assert.Equal(t, "deploy", aws["step"])
		assert.Equal(t, "codefloe.com", aws["forge"])
		var times struct {
			Exp int64 `json:"exp"`
			Iat int64 `json:"iat"`
		}
		require.NoError(t, json.Unmarshal(tokenPayload(t, deploy.Environment["AWS_ID_TOKEN"]), &times))
		assert.Equal(t, int64(65*60), times.Exp-times.Iat, "the workflow timeout plus 5 minutes")

		bao := tokenClaims(t, deploy.Environment["BAO_ID_TOKEN"])
		assert.Equal(t, []any{"https://bao.example.com", "crow"}, bao["aud"])

		assert.Equal(t, deploy.Environment["AWS_ID_TOKEN"], deploy.SecretMapping["AWS_ID_TOKEN"], "Kubernetes passes it through a Secret")
		require.Len(t, workflow.Config.Secrets, 2)
		masked := []string{workflow.Config.Secrets[0].Value, workflow.Config.Secrets[1].Value}
		assert.ElementsMatch(t, []string{deploy.Environment["AWS_ID_TOKEN"], deploy.Environment["BAO_ID_TOKEN"]}, masked, "tokens are masked in logs")
	})

	t.Run("fork", func(t *testing.T) {
		server.Config.Services.IDToken = issuer
		pipeline.FromFork = true
		t.Cleanup(func() { pipeline.FromFork = false })
		workflow := idTokenTestWorkflow()
		require.NoError(t, rpcServer.injectIDTokens(workflow))
		assert.NotContains(t, workflow.Config.Stages[1].Steps[0].Environment, "AWS_ID_TOKEN")
		assert.Empty(t, workflow.Config.Secrets)
	})

	t.Run("no step asks", func(t *testing.T) {
		server.Config.Services.IDToken = issuer
		workflow := cacheTestWorkflow()
		require.NoError(t, (&RPC{store: store_mocks.NewMockStore(t)}).injectIDTokens(workflow))
		assert.Empty(t, workflow.Config.Secrets)
	})
}
