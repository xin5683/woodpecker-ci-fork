// Copyright 2026 Crow CI Authors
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

package servers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/internal/instances"
	"codefloe.com/crowci/crow/v7/cli/output"
	crowmcp "codefloe.com/crowci/crow/v7/crow-go/mcp"
)

func addCmd() *cli.Command {
	return &cli.Command{
		Name:      "add",
		Usage:     "add a server",
		ArgsUsage: "<name> <url>",
		Description: `Adds a Crow server. Its forge hosts are read from the server, so the CLI
picks it inside any checkout whose git remote points at one of its forges.
Store a token afterwards with "crow server login <name>", or let the CLI read it
from an environment variable or a command with --token-env or --token-command.`,
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "default", Usage: "make this the default server"},
			&cli.StringSliceFlag{Name: "forge-host", Usage: "forge host served by this server (repeatable); skips detection"},
			&cli.StringFlag{Name: "token-env", Usage: "read the token from this environment variable"},
			&cli.StringFlag{Name: "token-command", Usage: "run this command to print the token (split on whitespace), e.g. \"pass crow/work\""},
			&cli.BoolFlag{Name: "no-detect", Usage: "do not ask the server for its forge hosts"},
		},
		Action: add,
	}
}

func add(ctx context.Context, c *cli.Command) error {
	if c.Args().Len() != 2 { //nolint:mnd
		return errors.New("usage: crow server add <name> <url>")
	}
	if c.String("token-env") != "" && c.String("token-command") != "" {
		return errors.New("pass only one of --token-env and --token-command")
	}
	store, err := openStore(c)
	if err != nil {
		return err
	}

	inst := crowmcp.Instance{
		Name:         c.Args().Get(0),
		URL:          strings.TrimRight(c.Args().Get(1), "/"),
		ForgeHosts:   c.StringSlice("forge-host"),
		TokenEnv:     c.String("token-env"),
		TokenCommand: strings.Fields(c.String("token-command")),
		Default:      c.Bool("default"),
	}
	if err := store.Add(inst); err != nil {
		return err
	}
	saved, _ := store.Get(inst.Name)
	if len(saved.ForgeHosts) == 0 && !c.Bool("no-detect") {
		detect(ctx, c, &saved)
		if err := store.Update(saved); err != nil {
			return err
		}
	}
	if err := save(c, store); err != nil {
		return err
	}

	fmt.Fprintf(c.Root().Writer, "Added server %q (%s)", saved.Name, saved.URL)
	if saved.Default {
		fmt.Fprint(c.Root().Writer, " as the default")
	}
	fmt.Fprintln(c.Root().Writer)
	if len(saved.ForgeHosts) > 0 {
		fmt.Fprintf(c.Root().Writer, "Forge hosts: %s\n", strings.Join(saved.ForgeHosts, ", "))
	}
	if !saved.HasExternalTokenSource() {
		fmt.Fprintf(c.Root().Writer, "Next: crow server login %s\n", saved.Name)
	}
	return nil
}

func loginCmd() *cli.Command {
	return &cli.Command{
		Name:      "login",
		Usage:     "store a personal access token for a server",
		ArgsUsage: "[name]",
		Description: `Prompts for a personal access token, checks it against the server and stores it.
The token is read from stdin when stdin is not a terminal. Without a name, the
default server is used.`,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "token", Usage: "token to store instead of prompting"},
		},
		Action: login,
	}
}

func login(ctx context.Context, c *cli.Command) error {
	store, err := openStore(c)
	if err != nil {
		return err
	}
	inst, err := nameArg(c, store)
	if err != nil {
		return err
	}
	if inst.HasExternalTokenSource() {
		return fmt.Errorf("server %q reads its token from %s; remove and re-add it without --token-env/--token-command to store one", inst.Name, tokenSource(store, inst))
	}

	token := c.String("token")
	if token == "" {
		if isTerminal(os.Stdin) {
			fmt.Fprintf(c.Root().ErrWriter, "Create a personal access token at %s/user/access-tokens\n", inst.URL)
		}
		if token, err = readToken(c, "Token: "); err != nil {
			return err
		}
	}
	if token == "" {
		return errors.New("no token given")
	}

	client := crowmcp.DefaultHTTPClientFactory(c.Root().Bool("skip-verify"))(inst.URL, func(context.Context, bool) (string, error) { return token, nil })
	user, err := client.Self()
	if err != nil {
		return fmt.Errorf("token rejected by %s: %w", inst.URL, err)
	}

	store.SetToken(inst.Name, token)
	if len(inst.ForgeHosts) == 0 {
		detect(ctx, c, &inst)
		if err := store.Update(inst); err != nil {
			return err
		}
	}
	if err := save(c, store); err != nil {
		return err
	}
	fmt.Fprintf(c.Root().Writer, "Logged in to %q as %s\n", inst.Name, user.Login)
	return nil
}

func logoutCmd() *cli.Command {
	return &cli.Command{
		Name:      "logout",
		Usage:     "forget the stored token of a server",
		ArgsUsage: "[name]",
		Action: func(_ context.Context, c *cli.Command) error {
			store, err := openStore(c)
			if err != nil {
				return err
			}
			inst, err := nameArg(c, store)
			if err != nil {
				return err
			}
			if !store.DeleteToken(inst.Name) {
				return fmt.Errorf("no token stored for %q", inst.Name)
			}
			if err := save(c, store); err != nil {
				return err
			}
			fmt.Fprintf(c.Root().Writer, "Removed the token of %q\n", inst.Name)
			return nil
		},
	}
}

// serverRow is one line of `crow server ls`.
type serverRow struct {
	Name       string   `json:"name"        yaml:"name"`
	URL        string   `json:"url"         yaml:"url"`
	ForgeHosts []string `json:"forge_hosts" yaml:"forge_hosts"`
	Default    bool     `json:"default"     yaml:"default"`
	Token      string   `json:"token"       yaml:"token"`
}

func listCmd() *cli.Command {
	return &cli.Command{
		Name:    "ls",
		Aliases: []string{"list"},
		Usage:   "list servers",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "output format: table, json, yaml", Value: "table"},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			store, err := openStore(c)
			if err != nil {
				return err
			}
			rows := make([]serverRow, 0, len(store.Instances))
			for _, inst := range store.Instances {
				rows = append(rows, serverRow{
					Name:       inst.Name,
					URL:        inst.URL,
					ForgeHosts: inst.ForgeHosts,
					Default:    inst.Default,
					Token:      tokenSource(store, inst),
				})
			}

			out := c.Root().Writer
			switch format, _ := output.ParseOutputOptions(c.String("output")); format {
			case "json":
				return output.WriteJSON(out, rows)
			case "yaml":
				return output.WriteYAML(out, rows)
			case "table":
			default:
				return fmt.Errorf("unknown output format %q", format)
			}

			if len(rows) == 0 {
				fmt.Fprintln(c.Root().ErrWriter, "No servers configured, add one with `crow server add <name> <url>`")
				return nil
			}
			tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0) //nolint:mnd
			fmt.Fprintln(tw, "NAME\tURL\tFORGE HOSTS\tTOKEN")
			for _, r := range rows {
				name := r.Name
				if r.Default {
					name += " (default)"
				}
				hosts := strings.Join(r.ForgeHosts, ",")
				if hosts == "" {
					hosts = "-"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", name, r.URL, hosts, r.Token)
			}
			return tw.Flush()
		},
	}
}

func currentCmd() *cli.Command {
	return &cli.Command{
		Name:  "current",
		Usage: "show which server commands use in the working directory, and why",
		Action: func(ctx context.Context, c *cli.Command) error {
			store, err := openStore(c)
			if err != nil {
				return err
			}
			server := c.Root().String("server")
			sel, err := store.Select(ctx, server, instances.GitDiscoverer{})
			if err != nil {
				return err
			}
			if sel == nil {
				if server == "" {
					return errors.New("no servers configured, add one with `crow server add <name> <url>`")
				}
				fmt.Fprintf(c.Root().Writer, "%s (not configured, from --server or CROW_SERVER)\n", server)
				return nil
			}
			fmt.Fprintf(c.Root().Writer, "%s\t%s\t(%s)\n", sel.Instance.Name, sel.Instance.URL, sel.Reason)
			if sel.Remote != nil {
				fmt.Fprintf(c.Root().Writer, "repository: %s on %s (remote %s)\n", sel.Remote.FullName, sel.Remote.Host, sel.Remote.Name)
			}
			return nil
		},
	}
}

func removeCmd() *cli.Command {
	return &cli.Command{
		Name:      "rm",
		Aliases:   []string{"remove"},
		Usage:     "remove a server and its stored token",
		ArgsUsage: "<name>",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "do not ask for confirmation"},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			name := c.Args().First()
			if name == "" {
				return errors.New("usage: crow server rm <name>")
			}
			store, err := openStore(c)
			if err != nil {
				return err
			}
			if _, ok := store.Get(name); !ok {
				return fmt.Errorf("unknown server %q, configured servers: %s", name, strings.Join(store.Names(), ", "))
			}
			if !c.Bool("force") {
				if !isTerminal(os.Stdin) {
					return errors.New("refusing to remove without confirmation; pass --force")
				}
				ok, err := confirm(c, fmt.Sprintf("Remove server %q and its stored token?", name))
				if err != nil {
					return err
				}
				if !ok {
					return errors.New("aborted")
				}
			}
			if err := store.Remove(name); err != nil {
				return err
			}
			if err := save(c, store); err != nil {
				return err
			}
			fmt.Fprintf(c.Root().Writer, "Removed server %q\n", name)
			return nil
		},
	}
}

func setDefaultCmd() *cli.Command {
	return &cli.Command{
		Name:      "set-default",
		Usage:     "make a server the default",
		ArgsUsage: "<name>",
		Action: func(_ context.Context, c *cli.Command) error {
			name := c.Args().First()
			if name == "" {
				return errors.New("usage: crow server set-default <name>")
			}
			store, err := openStore(c)
			if err != nil {
				return err
			}
			if err := store.SetDefault(name); err != nil {
				return err
			}
			if err := save(c, store); err != nil {
				return err
			}
			fmt.Fprintf(c.Root().Writer, "%q is now the default server\n", name)
			return nil
		},
	}
}

func refreshCmd() *cli.Command {
	return &cli.Command{
		Name:      "refresh",
		Usage:     "re-read the forge hosts of a server, or of all servers",
		ArgsUsage: "[name]",
		Action: func(ctx context.Context, c *cli.Command) error {
			store, err := openStore(c)
			if err != nil {
				return err
			}
			targets := store.Instances
			if name := c.Args().First(); name != "" {
				inst, ok := store.Get(name)
				if !ok {
					return fmt.Errorf("unknown server %q, configured servers: %s", name, strings.Join(store.Names(), ", "))
				}
				targets = []crowmcp.Instance{inst}
			}
			// Detected hosts are added to the existing ones, never replace
			// them: hosts set with --forge-host must survive a refresh.
			var errs []error
			for _, inst := range targets {
				hosts, err := instances.DetectForgeHosts(ctx, httpClient(c), inst.URL)
				if err != nil {
					errs = append(errs, fmt.Errorf("server %q: %w", inst.Name, err))
					continue
				}
				for _, h := range hosts {
					if !slices.ContainsFunc(inst.ForgeHosts, func(fh string) bool { return strings.EqualFold(fh, h) }) {
						inst.ForgeHosts = append(inst.ForgeHosts, h)
					}
				}
				if err := store.Update(inst); err != nil {
					return err
				}
				fmt.Fprintf(c.Root().Writer, "%s: %s\n", inst.Name, strings.Join(inst.ForgeHosts, ", "))
			}
			if err := save(c, store); err != nil {
				return err
			}
			return errors.Join(errs...)
		},
	}
}
