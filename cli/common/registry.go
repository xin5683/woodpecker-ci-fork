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
	"os"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	crow "codefloe.com/crowci/crow/v7/crow-go/crow"
)

// RegistryFlags returns the flags that describe a registry, shared by the
// add and update commands of every scope.
func RegistryFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:  "hostname",
			Usage: "registry hostname",
			Value: "docker.io",
		},
		&cli.StringFlag{
			Name:  "type",
			Usage: "how credentials are obtained: static, aws_ecr, gcp_artifact_registry or azure_acr (add only)",
		},
		&cli.StringFlag{
			Name:  "username",
			Usage: "registry username (static type)",
		},
		&cli.StringFlag{
			Name:  "password",
			Usage: "registry password, or the cloud secret of a provider type: AWS secret access key, Google service account key or Azure client secret; prefix with @ to read a file",
		},
		&cli.StringFlag{
			Name:  "aws-region",
			Usage: "AWS region (aws_ecr; defaults to the region in the hostname)",
		},
		&cli.StringFlag{
			Name:  "aws-access-key-id",
			Usage: "AWS access key ID (aws_ecr)",
		},
		&cli.StringFlag{
			Name:  "aws-role-arn",
			Usage: "IAM role to assume before getting the token (aws_ecr)",
		},
		&cli.StringFlag{
			Name:  "azure-tenant-id",
			Usage: "Microsoft Entra tenant ID (azure_acr)",
		},
		&cli.StringFlag{
			Name:  "azure-client-id",
			Usage: "Microsoft Entra application (client) ID (azure_acr)",
		},
	}
}

var registryProviderFlags = []string{"aws-region", "aws-access-key-id", "aws-role-arn", "azure-tenant-id", "azure-client-id"}

// RegistryFromFlags builds a registry from the flags of RegistryFlags. The
// provider settings are only sent when one of their flags is set. The server
// replaces the stored settings with them, so an update passes stored, which
// fetches the registry: the flags that are set then change only their own
// setting. An add passes nil.
func RegistryFromFlags(c *cli.Command, stored func() (*crow.Registry, error)) (*crow.Registry, error) {
	registry := &crow.Registry{
		Address:  c.String("hostname"),
		Username: c.String("username"),
		Password: c.String("password"),
		Type:     c.String("type"),
	}
	if path, ok := strings.CutPrefix(registry.Password, "@"); ok {
		out, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		registry.Password = string(out)
	}

	if !slices.ContainsFunc(registryProviderFlags, c.IsSet) {
		return registry, nil
	}
	cfg := crow.RegistryProviderConfig{}
	if stored != nil {
		current, err := stored()
		if err != nil {
			return nil, err
		}
		if current != nil && current.ProviderConfig != nil {
			cfg = *current.ProviderConfig
		}
	}
	for name, field := range map[string]*string{
		"aws-region":        &cfg.Region,
		"aws-access-key-id": &cfg.AccessKeyID,
		"aws-role-arn":      &cfg.RoleARN,
		"azure-tenant-id":   &cfg.TenantID,
		"azure-client-id":   &cfg.ClientID,
	} {
		if c.IsSet(name) {
			*field = c.String(name)
		}
	}
	registry.ProviderConfig = &cfg
	return registry, nil
}
