// Copyright 2026 Crow Authors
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

package repo

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/internal"
)

var repoRotateWebhookSecretCmd = &cli.Command{
	Name:      "rotate-webhook-secret",
	Usage:     "replace the repository webhook secret and recreate the forge webhook",
	ArgsUsage: "<repo-id|repo-full-name>",
	Action:    repoRotateWebhookSecret,
}

func repoRotateWebhookSecret(ctx context.Context, c *cli.Command) error {
	repoIDOrFullName := c.Args().First()
	client, err := internal.NewClient(ctx, c)
	if err != nil {
		return err
	}
	repoID, err := internal.ParseRepo(client, repoIDOrFullName)
	if err != nil {
		return err
	}

	if err := client.RepoRotateWebhookSecret(repoID); err != nil {
		return err
	}

	fmt.Printf("Rotated the webhook secret of repository %s, webhook URLs issued before are no longer accepted\n", repoIDOrFullName)
	return nil
}
