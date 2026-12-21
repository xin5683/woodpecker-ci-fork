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

// Package servers implements `crow server`, which manages the Crow servers
// the CLI talks to.
package servers

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"codefloe.com/crowci/crow/v7/cli/internal/instances"
	crowmcp "codefloe.com/crowci/crow/v7/crow-go/mcp"
)

const httpTimeout = 30 * time.Second

// Command exports the server command set.
var Command = NewCommand()

// NewCommand builds the server command set.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "server",
		Usage: "manage the Crow servers the CLI talks to",
		Description: `Servers are stored in the instances file ($XDG_CONFIG_HOME/crow/instances.yaml,
or the global --config path); tokens stored with "login" go to credentials.yaml next to it.

Commands that talk to a server use, in order: --server (a configured name or a URL),
the server whose forge hosts match a git remote of the working directory,
the default server, or the only configured server.`,
		Commands: []*cli.Command{
			addCmd(),
			loginCmd(),
			logoutCmd(),
			listCmd(),
			currentCmd(),
			removeCmd(),
			setDefaultCmd(),
			refreshCmd(),
		},
	}
}

func openStore(c *cli.Command) (*instances.Store, error) {
	return instances.Open(c.Root().String("config"))
}

// save writes the store and tells the user when mcp.yaml was migrated.
func save(c *cli.Command, store *instances.Store) error {
	legacy := store.ReadFrom
	if err := store.Save(); err != nil {
		return err
	}
	if store.Migrated() {
		fmt.Fprintf(c.Root().ErrWriter, "Moved the servers from %s to %s; %s is no longer read and can be deleted\n", legacy, store.Path, legacy)
	}
	return nil
}

// nameArg returns the server named by the first argument, else by the
// global --server, else the default (or only) server.
func nameArg(c *cli.Command, store *instances.Store) (crowmcp.Instance, error) {
	if server := c.Root().String("server"); c.Args().First() == "" && server != "" {
		// An unconfigured URL (e.g. a CROW_SERVER kept from before) does
		// not name a server here; fall through to the default.
		if instances.IsURL(server) {
			if inst, ok := store.ByURL(server); ok {
				return inst, nil
			}
		} else {
			if inst, ok := store.Get(server); ok {
				return inst, nil
			}
			return crowmcp.Instance{}, fmt.Errorf("unknown server %q, configured servers: %s", server, strings.Join(store.Names(), ", "))
		}
	}
	if name := c.Args().First(); name != "" {
		inst, ok := store.Get(name)
		if !ok {
			return crowmcp.Instance{}, fmt.Errorf("unknown server %q, configured servers: %s", name, strings.Join(store.Names(), ", "))
		}
		return inst, nil
	}
	if inst, ok := store.Default(); ok {
		return inst, nil
	}
	if len(store.Instances) == 1 {
		return store.Instances[0], nil
	}
	if len(store.Instances) == 0 {
		return crowmcp.Instance{}, errors.New("no servers configured, add one with `crow server add <name> <url>`")
	}
	return crowmcp.Instance{}, fmt.Errorf("pass a server name, configured servers: %s", strings.Join(store.Names(), ", "))
}

func httpClient(c *cli.Command) *http.Client {
	certs, err := x509.SystemCertPool()
	if err != nil {
		certs = nil
	}
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		base = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	base = base.Clone()
	base.TLSClientConfig = &tls.Config{
		RootCAs: certs,
		// #nosec G402 -- opt-in through --skip-verify.
		InsecureSkipVerify: c.Root().Bool("skip-verify"),
	}
	return &http.Client{Timeout: httpTimeout, Transport: base}
}

// detect fills the forge hosts of inst from the server, reporting failures
// as a warning.
func detect(ctx context.Context, c *cli.Command, inst *crowmcp.Instance) {
	hosts, err := instances.DetectForgeHosts(ctx, httpClient(c), inst.URL)
	switch {
	case err != nil:
		fmt.Fprintf(c.Root().ErrWriter, "warning: could not detect the forges of %s: %v\n", inst.URL, err)
		fmt.Fprintf(c.Root().ErrWriter, "         run `crow server refresh %s` later, or re-add it with --forge-host\n", inst.Name)
	case len(hosts) == 0:
		fmt.Fprintf(c.Root().ErrWriter, "warning: %s reports no forges\n", inst.URL)
	default:
		inst.ForgeHosts = hosts
	}
}

func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd())) //nolint:gosec // file descriptors fit into int
}

// readToken prompts for a token on a terminal, or reads the first line of
// stdin when it is piped.
func readToken(c *cli.Command, prompt string) (string, error) {
	if isTerminal(os.Stdin) {
		fmt.Fprint(c.Root().ErrWriter, prompt)
		buf, err := term.ReadPassword(int(os.Stdin.Fd())) //nolint:gosec // file descriptors fit into int
		fmt.Fprintln(c.Root().ErrWriter)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(buf)), nil
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func confirm(c *cli.Command, prompt string) (bool, error) {
	fmt.Fprint(c.Root().ErrWriter, prompt+" [y/N] ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes", nil
}

func tokenSource(store *instances.Store, inst crowmcp.Instance) string {
	switch {
	case inst.TokenEnv != "":
		return "env " + inst.TokenEnv
	case len(inst.TokenCommand) > 0:
		return "command"
	case store.HasStoredToken(inst.Name):
		return "stored"
	default:
		return "none"
	}
}
