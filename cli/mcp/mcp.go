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

// Package mcp provides the "crow mcp" command, a Model Context Protocol server
// over stdio for debugging pipelines from coding agents.
package mcp

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/internal/instances"
	"codefloe.com/crowci/crow/v7/cli/lint"
	crowmcp "codefloe.com/crowci/crow/v7/crow-go/mcp"
	"codefloe.com/crowci/crow/v7/shared/constant"
	"codefloe.com/crowci/crow/v7/version"
)

// Command exports the mcp command.
var Command = &cli.Command{
	Name:  "mcp",
	Usage: "run a Model Context Protocol server over stdio for coding agents",
	Description: `Serves tools to find, read and wait on pipelines across one or more Crow instances.
Instances come from the instances file managed with "crow server"; without one, --server and --token are used.`,
	Action: run,
	Flags: []cli.Flag{
		&cli.StringFlag{
			Sources: cli.EnvVars("CROW_MCP_CONFIG"),
			Name:    "config",
			Usage:   "path to the instances file (default: the global --config, else $XDG_CONFIG_HOME/crow/instances.yaml, else mcp.yaml next to it)",
		},
		&cli.BoolFlag{
			Sources: cli.EnvVars("CROW_MCP_ALLOW_WRITE"),
			Name:    "allow-write",
			Usage:   "register tools that restart or cancel pipelines",
		},
	},
}

// loadConfig reads the instances file at path (the default location if
// empty) with its stored tokens, falling back to a single instance from the
// CLI's server and token.
func loadConfig(path, server, token string, warn io.Writer) (*crowmcp.Config, error) {
	store, err := instances.Open(path)
	if err != nil {
		return nil, err
	}
	if len(store.Instances) > 0 {
		cfg := store.Config()
		// Servers added without a token yet must not disable the others.
		usable := cfg.Instances[:0]
		for _, inst := range cfg.Instances {
			if !inst.HasTokenSource() {
				fmt.Fprintf(warn, "crow mcp: skipping server %q, it has no token (run `crow server login %s`)\n", inst.Name, inst.Name)
				continue
			}
			usable = append(usable, inst)
		}
		if len(usable) == 0 {
			return nil, fmt.Errorf("no server in %s has a token: run `crow server login <name>`", store.Path)
		}
		cfg.Instances = usable
		return cfg, nil
	}
	if server == "" || token == "" {
		return nil, fmt.Errorf("no instances: add one with `crow server add`, create %s, or set CROW_SERVER and CROW_TOKEN", store.Path)
	}
	if !instances.IsURL(server) {
		return nil, fmt.Errorf("CROW_SERVER %q is not a URL and no instances are configured in %s", server, store.Path)
	}
	return &crowmcp.Config{Instances: []crowmcp.Instance{crowmcp.NewStaticInstance(strings.TrimRight(server, "/"), token)}}, nil
}

// confinedLinter lints config files below root only, so the tool cannot be
// used to read arbitrary files through parse error snippets.
func confinedLinter(root string) crowmcp.Linter {
	return func(ctx context.Context, paths []string) (string, error) {
		absRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			return "", err
		}
		resolved := make([]string, 0, len(paths))
		for _, p := range paths {
			if !filepath.IsAbs(p) {
				p = filepath.Join(absRoot, p)
			}
			real, err := filepath.EvalSymlinks(p)
			if err != nil {
				return "", fmt.Errorf("lint path %q: %w", p, err)
			}
			rel, err := filepath.Rel(absRoot, real)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return "", fmt.Errorf("lint path %q is outside the working directory", p)
			}
			info, err := os.Stat(real)
			if err != nil {
				return "", err
			}
			if !info.IsDir() && !isConfigFile(real) {
				return "", fmt.Errorf("lint path %q is not a .yaml, .yml or .jsonnet file", p)
			}
			resolved = append(resolved, real)
		}
		return lint.LintPaths(ctx, resolved, lint.Options{
			PluginsPrivilegedMatchType: "semver",
			PluginsTrustedClone:        constant.TrustedClonePlugins,
		})
	}
}

func isConfigFile(name string) bool {
	ext := filepath.Ext(name)
	return ext == ".yaml" || ext == ".yml" || ext == ".jsonnet"
}

func run(ctx context.Context, c *cli.Command) error {
	server, token := c.String("server"), c.String("token")
	path := c.String("config")
	var cfg *crowmcp.Config
	var err error
	if root := c.Root().String("config"); path == "" && root != "" {
		// `crow mcp` ignored the global --config/CROW_CONFIG before; a
		// leftover value that is no instances file must not break it.
		if cfg, err = loadConfig(root, server, token, os.Stderr); err != nil {
			fmt.Fprintf(os.Stderr, "crow mcp: ignoring --config/CROW_CONFIG: %v\n", err)
			cfg = nil
		}
	}
	if cfg == nil {
		cfg, err = loadConfig(path, server, token, os.Stderr)
	}
	var reg *crowmcp.Registry
	if err == nil {
		reg, err = crowmcp.NewRegistry(cfg, crowmcp.DefaultHTTPClientFactory(c.Bool("skip-verify")))
	}
	if err != nil {
		// Exiting here only shows the agent a closed connection, so serve
		// anyway and let every pipeline tool return the setup error.
		fmt.Fprintf(os.Stderr, "crow mcp: %v\n", err)
		reg = crowmcp.NewUnconfiguredRegistry(fmt.Errorf("crow mcp is not set up: %w", err))
	}

	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	srv := crowmcp.NewServer(reg, crowmcp.Options{
		AllowWrite: c.Bool("allow-write"),
		Discoverer: instances.GitDiscoverer{Dir: wd},
		Linter:     confinedLinter(wd),
		Version:    version.String(),
	})
	return srv.Run(ctx, &mcp.StdioTransport{})
}
