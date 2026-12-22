// Copyright 2023 Woodpecker Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package registry

import (
	"context"

	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/common"
	"codefloe.com/crowci/crow/v7/cli/internal"
	crow "codefloe.com/crowci/crow/v7/crow-go/crow"
)

var registryUpdateCmd = &cli.Command{
	Name:      "update",
	Usage:     "update a registry",
	ArgsUsage: "[repo-id|repo-full-name]",
	Action:    registryUpdate,
	Flags: append([]cli.Flag{
		common.RepoFlag,
	}, common.RegistryFlags()...),
}

func registryUpdate(ctx context.Context, c *cli.Command) error {
	client, err := internal.NewClient(ctx, c)
	if err != nil {
		return err
	}

	repoID, err := parseTargetArgs(client, c)
	if err != nil {
		return err
	}

	registry, err := common.RegistryFromFlags(c, func() (*crow.Registry, error) {
		return client.Registry(repoID, c.String("hostname"))
	})
	if err != nil {
		return err
	}

	_, err = client.RegistryUpdate(repoID, registry)
	return err
}
