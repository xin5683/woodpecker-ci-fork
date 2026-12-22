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

package common

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	crow "codefloe.com/crowci/crow/v7/crow-go/crow"
)

func registryFromArgs(t *testing.T, stored func() (*crow.Registry, error), args ...string) *crow.Registry {
	t.Helper()
	var got *crow.Registry
	cmd := &cli.Command{
		Name:  "registry",
		Flags: RegistryFlags(),
		Action: func(_ context.Context, c *cli.Command) error {
			var err error
			got, err = RegistryFromFlags(c, stored)
			return err
		},
	}
	require.NoError(t, cmd.Run(context.Background(), append([]string{"registry"}, args...)))
	return got
}

func TestRegistryFromFlagsAdd(t *testing.T) {
	key := filepath.Join(t.TempDir(), "key.json")
	require.NoError(t, os.WriteFile(key, []byte(`{"type":"service_account"}`), 0o600))

	reg := registryFromArgs(t, nil, "--type", "gcp_artifact_registry", "--hostname", "europe-docker.pkg.dev", "--password", "@"+key)
	assert.Equal(t, "gcp_artifact_registry", reg.Type)
	assert.JSONEq(t, `{"type":"service_account"}`, reg.Password, "@ reads the secret from a file")
	assert.Nil(t, reg.ProviderConfig, "no provider flag, no provider settings")

	reg = registryFromArgs(t, nil, "--type", "aws_ecr", "--aws-access-key-id", "AKIA", "--aws-region", "eu-west-1")
	assert.Equal(t, &crow.RegistryProviderConfig{AccessKeyID: "AKIA", Region: "eu-west-1"}, reg.ProviderConfig)
}

func TestRegistryFromFlagsUpdateMergesStoredSettings(t *testing.T) {
	fetched := 0
	stored := func() (*crow.Registry, error) {
		fetched++
		return &crow.Registry{ProviderConfig: &crow.RegistryProviderConfig{
			Auth: "static", AccessKeyID: "OLD", Region: "eu-central-1", RoleARN: "arn:aws:iam::123456789012:role/pull",
		}}, nil
	}

	reg := registryFromArgs(t, stored, "--aws-access-key-id", "NEW")
	assert.Equal(t, &crow.RegistryProviderConfig{
		Auth: "static", AccessKeyID: "NEW", Region: "eu-central-1", RoleARN: "arn:aws:iam::123456789012:role/pull",
	}, reg.ProviderConfig, "settings without a flag keep their stored value")

	reg = registryFromArgs(t, stored, "--aws-role-arn", "")
	assert.Empty(t, reg.ProviderConfig.RoleARN, "a flag set to empty clears its setting")
	assert.Equal(t, "OLD", reg.ProviderConfig.AccessKeyID)

	fetched = 0
	reg = registryFromArgs(t, stored, "--password", "new-secret")
	assert.Nil(t, reg.ProviderConfig)
	assert.Zero(t, fetched, "the registry is only fetched for provider flags")
}
