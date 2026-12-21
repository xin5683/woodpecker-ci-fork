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

package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/internal"
	crow "codefloe.com/crowci/crow/v7/crow-go/crow"
)

var userAddCmd = newUserAddCmd()

func newUserAddCmd() *cli.Command {
	return &cli.Command{
		Name:      "add",
		Usage:     "add a user",
		ArgsUsage: "<username>",
		Flags: []cli.Flag{
			&cli.StringSliceFlag{Name: "role", Usage: "instance role (operator, secrets-manager, auditor); repeatable"},
			&cli.StringFlag{Name: "forge-remote-id", Usage: "id of the user at the forge; lets the user sign in through the forge when registration is closed"},
			&cli.Int64Flag{Name: "forge-id", Usage: "id of the forge --forge-remote-id belongs to (default: the main forge)"},
		},
		Action: userAdd,
	}
}

func userAdd(ctx context.Context, c *cli.Command) error {
	login := c.Args().First()
	if c.IsSet("forge-remote-id") && c.String("forge-remote-id") == "" {
		return errors.New("--forge-remote-id must not be empty")
	}
	if c.IsSet("forge-id") && !c.IsSet("forge-remote-id") {
		return errors.New("--forge-id requires --forge-remote-id")
	}

	client, err := internal.NewClient(ctx, c)
	if err != nil {
		return err
	}

	in := &crow.User{
		Login:         login,
		ForgeID:       c.Int64("forge-id"),
		ForgeRemoteID: c.String("forge-remote-id"),
	}
	if c.IsSet("role") {
		roles := c.StringSlice("role")
		in.Roles = &roles
	}
	user, err := client.UserPost(in)
	if err != nil {
		return err
	}
	fmt.Printf("Successfully added user %s\n", user.Login)
	return nil
}
