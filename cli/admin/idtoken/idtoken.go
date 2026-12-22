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

// Package idtoken holds the commands that manage the keys signing the OIDC
// ID tokens of pipeline steps.
package idtoken

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/internal"
)

// Command exports the id-token command set.
var Command = &cli.Command{
	Name:  "id-token",
	Usage: "manage the keys that sign the OIDC ID tokens of pipeline steps",
	Commands: []*cli.Command{
		rotateCmd,
	},
}

var rotateCmd = &cli.Command{
	Name:  "rotate",
	Usage: "create a signing key that signs at once",
	Flags: []cli.Flag{
		&cli.BoolFlag{
			Name:  "revoke",
			Usage: "also drop every other key from the JWKS, so verifiers that fetch it again reject tokens they signed",
		},
	},
	Action: rotate,
}

func rotate(ctx context.Context, c *cli.Command) error {
	client, err := internal.NewClient(ctx, c)
	if err != nil {
		return err
	}
	revoke := c.Bool("revoke")
	if err := client.RotateIDTokenKey(revoke); err != nil {
		return err
	}
	if revoke {
		fmt.Fprintln(c.Root().Writer, "Rotated the ID token key and revoked the previous keys.")
		return nil
	}
	fmt.Fprintln(c.Root().Writer, "Rotated the ID token key.")
	return nil
}
