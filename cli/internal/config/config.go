package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/internal/instances"
)

var skipSetupForCommands = []string{"help", "h", "version", "update", "lint", "exec", "completion", "mcp", "server"}

// Load picks the Crow server and token for the command and stores them in
// the server and token flags.
//
// A --server URL together with a token is used as given. Otherwise the
// server comes from the instances file: the instance named by --server, the
// one serving the git remotes of the working directory, the default, or the
// only one configured.
func Load(ctx context.Context, c *cli.Command) error {
	if firstArg := c.Args().First(); slices.Contains(skipSetupForCommands, firstArg) {
		return nil
	}

	server := strings.TrimRight(c.String("server"), "/")
	token := c.String("token")

	if !instances.IsURL(server) || token == "" {
		sel, err := selectInstance(ctx, c.String("config"), server)
		if err != nil {
			return err
		}
		if sel != nil {
			return apply(ctx, c, sel, token)
		}
	}

	if server != "" && !instances.IsURL(server) {
		fmt.Fprintf(os.Stderr, "Server address %q is missing protocol scheme.\n", server)
		fmt.Fprintf(os.Stderr, "Please set CROW_SERVER with http:// or https:// prefix (e.g. CROW_SERVER=https://%s)\n", server)
		return errors.New("invalid server configuration")
	}
	if server != "" && token == "" {
		return fmt.Errorf("no token for %s: set CROW_TOKEN or --token, or add the server with `crow server add` and `crow server login`", server)
	}
	if server == "" || token == "" {
		fmt.Fprintln(os.Stderr, "crow needs a server: add one with `crow server add <name> <url>` and `crow server login`, or set CROW_SERVER and CROW_TOKEN (or --server <url> --token <token>)")
		return errors.New("missing required configuration")
	}

	log.Debug().Str("server", server).Msg("using server from flags or environment")
	return c.Set("server", server)
}

func selectInstance(ctx context.Context, path, server string) (*instances.Selection, error) {
	store, err := instances.Open(path)
	if err != nil {
		return nil, err
	}
	// A bare host name (with a dot or a port) is a scheme-less URL, not a
	// server name, unless such a server is configured; keep the error about
	// the missing scheme then.
	if server != "" && !instances.IsURL(server) {
		if _, ok := store.Get(server); !ok && strings.ContainsAny(server, ".:") {
			return nil, nil
		}
	}
	return store.Select(ctx, server, instances.GitDiscoverer{})
}

func apply(ctx context.Context, c *cli.Command, sel *instances.Selection, token string) error {
	inst := sel.Instance
	// A token given on the command line wins over the configured one.
	// CROW_TOKEN from the environment is never sent to a configured server:
	// it is usually exported for some other server.
	if token != "" && !fromEnv(token) {
		inst = inst.WithToken(token)
	}
	if !inst.HasTokenSource() {
		return fmt.Errorf("server %q has no token: run `crow server login %s` or pass --token", inst.Name, inst.Name)
	}
	tok, err := inst.Token(ctx)
	if err != nil {
		return err
	}

	log.Debug().Str("server", inst.Name).Str("url", inst.URL).Str("reason", sel.Reason).Msg("using configured server")
	if err := c.Set("server", inst.URL); err != nil {
		return err
	}
	if err := c.Set("token", tok); err != nil {
		return err
	}
	instances.SetActive(sel)
	return nil
}

// fromEnv reports whether the token flag got its value from the environment
// rather than from --token.
func fromEnv(token string) bool {
	for _, env := range []string{"CROW_TOKEN", "WOODPECKER_TOKEN"} {
		if v := os.Getenv(env); v != "" && v == token {
			return true
		}
	}
	return false
}
