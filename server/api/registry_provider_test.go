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

package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	manager_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	registry_credentials "codefloe.com/crowci/crow/v7/server/services/registry/credentials"
	registry_mocks "codefloe.com/crowci/crow/v7/server/services/registry/mocks"
)

type stubMinter struct {
	verified []*model.Registry
	err      error
}

func (s *stubMinter) Credential(context.Context, *model.Registry, time.Duration) (registry_credentials.Credential, error) {
	return registry_credentials.Credential{}, errors.New("not used")
}

func (s *stubMinter) Verify(_ context.Context, reg *model.Registry) error {
	s.verified = append(s.verified, reg)
	return s.err
}

func setupRegistryAPI(t *testing.T, minter registry_credentials.Minter) *registry_mocks.MockService {
	t.Helper()
	regService := registry_mocks.NewMockService(t)
	mgr := manager_mocks.NewMockManager(t)
	mgr.On("RegistryService").Return(regService).Maybe()

	prevManager, prevMinter := server.Config.Services.Manager, server.Config.Services.RegistryCredentials
	server.Config.Services.Manager = mgr
	server.Config.Services.RegistryCredentials = minter
	t.Cleanup(func() {
		server.Config.Services.Manager, server.Config.Services.RegistryCredentials = prevManager, prevMinter
	})
	return regService
}

func ecrBody() PostRegistryBody {
	return PostRegistryBody{
		Address:        "123456789012.dkr.ecr.eu-central-1.amazonaws.com",
		Username:       "ignored",
		Password:       "secret-access-key",
		Type:           model.RegistryTypeAWSECR,
		ProviderConfig: &model.RegistryProviderConfig{AccessKeyID: "AKIATEST"},
	}
}

func TestPostGlobalRegistryProvider(t *testing.T) {
	minter := &stubMinter{}
	regService := setupRegistryAPI(t, minter)
	regService.On("GlobalRegistryCreate", mock.MatchedBy(func(r *model.Registry) bool {
		return r.Type == model.RegistryTypeAWSECR && r.Username == "" && r.Password == "secret-access-key" &&
			r.ProviderConfig.AccessKeyID == "AKIATEST" && r.ProviderConfig.Auth == model.RegistryAuthStatic
	})).Return(nil)

	out, err := PostGlobalRegistry(context.Background(), &PostGlobalRegistryInput{Body: ecrBody()})
	require.NoError(t, err)
	assert.Empty(t, out.Body.Password, "the secret is never returned")
	assert.Equal(t, model.RegistryTypeAWSECR, out.Body.Type)
	assert.Equal(t, "AKIATEST", out.Body.ProviderConfig.AccessKeyID)
	require.Len(t, minter.verified, 1, "the settings are checked before saving")
}

func TestPostGlobalRegistryProviderRejected(t *testing.T) {
	minter := &stubMinter{err: errors.New("the security token included in the request is invalid")}
	setupRegistryAPI(t, minter)

	_, err := PostGlobalRegistry(context.Background(), &PostGlobalRegistryInput{Body: ecrBody()})
	var statusErr huma.StatusError
	require.ErrorAs(t, err, &statusErr)
	assert.Equal(t, http.StatusUnprocessableEntity, statusErr.GetStatus())
	assert.Contains(t, err.Error(), "security token included in the request is invalid")
}

func TestPostGlobalRegistryProviderWithoutMinter(t *testing.T) {
	setupRegistryAPI(t, nil)
	_, err := PostGlobalRegistry(context.Background(), &PostGlobalRegistryInput{Body: ecrBody()})
	require.Error(t, err)
	assert.Contains(t, err.Error(), errRegistryCredentialsUnavailable.Error())
}

func TestPostGlobalRegistryStaticIsNotVerified(t *testing.T) {
	minter := &stubMinter{}
	regService := setupRegistryAPI(t, minter)
	regService.On("GlobalRegistryCreate", mock.MatchedBy(func(r *model.Registry) bool {
		return r.Type == model.RegistryTypeStatic && r.Username == "crow"
	})).Return(nil)

	_, err := PostGlobalRegistry(context.Background(), &PostGlobalRegistryInput{Body: PostRegistryBody{
		Address: "ghcr.io", Username: "crow", Password: "pat",
	}})
	require.NoError(t, err)
	assert.Empty(t, minter.verified)
}

func TestPatchGlobalRegistryKeepsTypeAndSecret(t *testing.T) {
	minter := &stubMinter{}
	regService := setupRegistryAPI(t, minter)
	stored := &model.Registry{
		ID: 3, Address: "crowci.azurecr.io", Password: "client-secret", Type: model.RegistryTypeAzureACR,
		ProviderConfig: model.RegistryProviderConfig{Auth: model.RegistryAuthStatic, TenantID: "8f14e45f-ceea-467f-a0f1-5a4e3d2b1c0d", ClientID: "8f14e45f-ceea-467f-a0f1-5a4e3d2b1c0d"},
	}
	regService.On("GlobalRegistryFind", "crowci.azurecr.io").Return(stored, nil)
	newClient := "0cc175b9-c0f1-46a8-b1c0-a1b2c3d4e5f6"
	regService.On("GlobalRegistryUpdate", mock.MatchedBy(func(r *model.Registry) bool {
		return r.Type == model.RegistryTypeAzureACR && r.Password == "client-secret" && r.ProviderConfig.ClientID == newClient
	})).Return(nil)

	cfg := stored.ProviderConfig
	cfg.ClientID = newClient
	_, err := PatchGlobalRegistry(context.Background(), &PatchGlobalRegistryInput{
		Registry: "crowci.azurecr.io",
		Body:     PatchRegistryBody{ProviderConfig: &cfg},
	})
	require.NoError(t, err)
	require.Len(t, minter.verified, 1)
}
