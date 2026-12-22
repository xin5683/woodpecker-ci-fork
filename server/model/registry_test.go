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

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRegistryValidateAddress(t *testing.T) {
	valid := []string{"docker.io", "rg.fr-par.scw.cloud", "registry.example.com:5000", "localhost:5000"}
	for _, addr := range valid {
		r := &Registry{Address: addr, Username: "u", Password: "p"}
		assert.NoError(t, r.Validate(), addr)
	}

	invalid := []string{"rg.fr-par.scw.cloud/gudjam", "quay.io/org", "https://docker.io", "docker.io?x", "user@docker.io", "docker .io"}
	for _, addr := range invalid {
		r := &Registry{Address: addr, Username: "u", Password: "p"}
		assert.ErrorIs(t, r.Validate(), errRegistryAddressNotHost, addr)
	}
}

func TestRegistryValidateProvider(t *testing.T) {
	const (
		ecrAddress = "123456789012.dkr.ecr.eu-central-1.amazonaws.com"
		guid       = "8f14e45f-ceea-467f-a0f1-5a4e3d2b1c0d"
		saKey      = `{"type":"service_account","client_email":"crow@example.iam.gserviceaccount.com"}`
	)
	tests := []struct {
		name string
		reg  Registry
		err  error
	}{
		{
			name: "ecr",
			reg:  Registry{Type: RegistryTypeAWSECR, Address: ecrAddress, Password: "s", ProviderConfig: RegistryProviderConfig{AccessKeyID: "AKIA"}},
		},
		{
			name: "ecr with role and region",
			reg: Registry{Type: RegistryTypeAWSECR, Address: ecrAddress, Password: "s", ProviderConfig: RegistryProviderConfig{
				AccessKeyID: "AKIA", Region: "us-east-1", RoleARN: "arn:aws:iam::123456789012:role/crow-pull",
			}},
		},
		{
			name: "ecr needs an ecr address",
			reg:  Registry{Type: RegistryTypeAWSECR, Address: "ghcr.io", Password: "s", ProviderConfig: RegistryProviderConfig{AccessKeyID: "AKIA"}},
			err:  errRegistryAddressInvalid,
		},
		{
			name: "ecr needs an access key id",
			reg:  Registry{Type: RegistryTypeAWSECR, Address: ecrAddress, Password: "s"},
			err:  errRegistryProviderConfig,
		},
		{
			name: "ecr rejects a malformed role",
			reg:  Registry{Type: RegistryTypeAWSECR, Address: ecrAddress, Password: "s", ProviderConfig: RegistryProviderConfig{AccessKeyID: "AKIA", RoleARN: "crow"}},
			err:  errRegistryProviderConfig,
		},
		{
			name: "ecr needs a secret",
			reg:  Registry{Type: RegistryTypeAWSECR, Address: ecrAddress, ProviderConfig: RegistryProviderConfig{AccessKeyID: "AKIA"}},
			err:  errRegistryPasswordInvalid,
		},
		{
			name: "gar",
			reg:  Registry{Type: RegistryTypeGCPArtifactRegistry, Address: "europe-docker.pkg.dev", Password: saKey},
		},
		{
			name: "gar accepts gcr.io",
			reg:  Registry{Type: RegistryTypeGCPArtifactRegistry, Address: "eu.gcr.io", Password: saKey},
		},
		{
			name: "gar needs a service account key",
			reg:  Registry{Type: RegistryTypeGCPArtifactRegistry, Address: "europe-docker.pkg.dev", Password: "not json"},
			err:  errRegistryPasswordInvalid,
		},
		{
			name: "acr",
			reg:  Registry{Type: RegistryTypeAzureACR, Address: "crowci.azurecr.io", Password: "s", ProviderConfig: RegistryProviderConfig{TenantID: guid, ClientID: guid}},
		},
		{
			name: "acr needs guids",
			reg:  Registry{Type: RegistryTypeAzureACR, Address: "crowci.azurecr.io", Password: "s", ProviderConfig: RegistryProviderConfig{TenantID: "tenant", ClientID: guid}},
			err:  errRegistryProviderConfig,
		},
		{
			name: "provider needs no username",
			reg:  Registry{Type: RegistryTypeAzureACR, Address: "crowci.azurecr.io", Password: "s", ProviderConfig: RegistryProviderConfig{TenantID: guid, ClientID: guid}},
		},
		{
			name: "only static auth exists",
			reg: Registry{Type: RegistryTypeAzureACR, Address: "crowci.azurecr.io", Password: "s", ProviderConfig: RegistryProviderConfig{
				Auth: "oidc", TenantID: guid, ClientID: guid,
			}},
			err: errRegistryAuthInvalid,
		},
		{
			name: "unknown type",
			reg:  Registry{Type: "quay", Address: "quay.io", Username: "u", Password: "s"},
			err:  errRegistryTypeInvalid,
		},
		{
			name: "static still needs a username",
			reg:  Registry{Type: RegistryTypeStatic, Address: "quay.io", Password: "s"},
			err:  errRegistryUsernameInvalid,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.reg.Validate()
			if tt.err == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

func TestRegistryNormalize(t *testing.T) {
	provider := &Registry{Type: RegistryTypeAWSECR, Username: "left over"}
	provider.Normalize()
	assert.Empty(t, provider.Username)
	assert.Equal(t, RegistryAuthStatic, provider.ProviderConfig.Auth)

	static := &Registry{Username: "u", ProviderConfig: RegistryProviderConfig{Region: "eu-west-1"}}
	static.Normalize()
	assert.Equal(t, RegistryTypeStatic, static.Type)
	assert.Equal(t, RegistryProviderConfig{}, static.ProviderConfig)
}

func TestECRRegion(t *testing.T) {
	assert.Equal(t, "eu-central-1", ECRRegion("123456789012.dkr.ecr.eu-central-1.amazonaws.com"))
	assert.Equal(t, "cn-north-1", ECRRegion("123456789012.dkr.ecr.cn-north-1.amazonaws.com.cn"))
	assert.Empty(t, ECRRegion("ghcr.io"))
}

func TestRegistryCopyKeepsProviderSettings(t *testing.T) {
	reg := &Registry{ID: 1, Address: "crowci.azurecr.io", Password: "secret", Type: RegistryTypeAzureACR, ProviderConfig: RegistryProviderConfig{ClientID: "c"}}
	c := reg.Copy()
	assert.Empty(t, c.Password)
	assert.Equal(t, RegistryTypeAzureACR, c.Type)
	assert.Equal(t, "c", c.ProviderConfig.ClientID)
}
