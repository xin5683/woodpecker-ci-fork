package config_test

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/internal/config"
	"codefloe.com/crowci/crow/v7/cli/internal/instances"
	crowmcp "codefloe.com/crowci/crow/v7/crow-go/mcp"
)

type result struct{ server, token string }

// testFlags returns fresh copies of the global flags Load reads; the shared
// common.GlobalFlags keep their values between runs.
func testFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "config", Sources: cli.EnvVars("CROW_CONFIG")},
		&cli.StringFlag{Name: "server", Aliases: []string{"s"}, Sources: cli.EnvVars("CROW_SERVER", "WOODPECKER_SERVER")},
		&cli.StringFlag{Name: "token", Aliases: []string{"t"}, Sources: cli.EnvVars("CROW_TOKEN", "WOODPECKER_TOKEN")},
	}
}

func load(t *testing.T, args ...string) (result, error) {
	t.Helper()
	var got result
	app := &cli.Command{
		Name:      "crow",
		Flags:     testFlags(),
		Before:    func(ctx context.Context, c *cli.Command) (context.Context, error) { return ctx, config.Load(ctx, c) },
		Writer:    io.Discard,
		ErrWriter: io.Discard,
		Commands: []*cli.Command{{
			Name: "ping",
			Action: func(_ context.Context, c *cli.Command) error {
				got = result{c.String("server"), c.String("token")}
				return nil
			},
		}},
	}
	err := app.Run(t.Context(), append(append([]string{"crow"}, args...), "ping"))
	return got, err
}

func writeStore(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), instances.FileName)
	s, err := instances.Open(path)
	require.NoError(t, err)
	require.NoError(t, s.Add(crowmcp.Instance{Name: "work", URL: "https://ci.work.example", ForgeHosts: []string{"git.work.example"}}))
	require.NoError(t, s.Add(crowmcp.Instance{Name: "floe", URL: "https://ci.codefloe.com", ForgeHosts: []string{"codefloe.com"}}))
	s.SetToken("work", "work-token")
	require.NoError(t, s.Save())
	return path
}

func TestLoad(t *testing.T) {
	t.Setenv("CROW_SERVER", "")
	t.Setenv("CROW_TOKEN", "")
	// Outside a git checkout, so remotes play no part.
	t.Chdir(t.TempDir())
	cfg := writeStore(t)

	tests := []struct {
		name    string
		args    []string
		want    result
		wantErr string
	}{
		{name: "url and token are used as given", args: []string{"--config", cfg, "--server", "https://x.example/", "--token", "t"}, want: result{"https://x.example", "t"}},
		{name: "default server with stored token", args: []string{"--config", cfg}, want: result{"https://ci.work.example", "work-token"}},
		{name: "server by name", args: []string{"--config", cfg, "--server", "work"}, want: result{"https://ci.work.example", "work-token"}},
		{name: "configured url without token uses stored token", args: []string{"--config", cfg, "--server", "https://ci.work.example"}, want: result{"https://ci.work.example", "work-token"}},
		{name: "explicit server takes --token when nothing is stored", args: []string{"--config", cfg, "--server", "floe", "--token", "t"}, want: result{"https://ci.codefloe.com", "t"}},
		{name: "--token wins over the stored token", args: []string{"--config", cfg, "--server", "work", "--token", "t"}, want: result{"https://ci.work.example", "t"}},
		{name: "--token applies to the implicitly picked server", args: []string{"--config", cfg, "--token", "t"}, want: result{"https://ci.work.example", "t"}},
		{name: "unknown name", args: []string{"--config", cfg, "--server", "nope"}, wantErr: "configured servers: work, floe"},
		{name: "server without token", args: []string{"--config", cfg, "--server", "floe"}, wantErr: "crow server login floe"},
		{name: "bare host keeps scheme error", args: []string{"--config", cfg, "--server", "ci.example.com", "--token", "t"}, wantErr: "invalid server configuration"},
		{name: "host with port keeps scheme error", args: []string{"--config", cfg, "--server", "localhost:8000", "--token", "t"}, wantErr: "invalid server configuration"},
		{name: "bare host without token keeps scheme error", args: []string{"--config", cfg, "--server", "ci.example.com"}, wantErr: "invalid server configuration"},
		{name: "unconfigured url without token", args: []string{"--config", cfg, "--server", "https://x.example"}, wantErr: "no token for https://x.example"},
		{name: "no config and no flags", args: []string{"--config", filepath.Join(t.TempDir(), "none.yaml")}, wantErr: "missing required configuration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := load(t, tt.args...)
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLoadDoesNotSendTokenToImplicitServer(t *testing.T) {
	t.Setenv("CROW_SERVER", "")
	t.Chdir(t.TempDir())
	cfg := writeStore(t)

	s, err := instances.Open(cfg)
	require.NoError(t, err)
	require.NoError(t, s.SetDefault("floe"))
	require.NoError(t, s.Save())

	// CROW_TOKEN may belong to another server; the implicitly picked default
	// must not receive it.
	t.Setenv("CROW_TOKEN", "unrelated")
	_, err = load(t, "--config", cfg)
	assert.ErrorContains(t, err, "crow server login floe")
}

func TestLoadDoesNotSendEnvTokenToNamedServer(t *testing.T) {
	t.Setenv("CROW_SERVER", "")
	t.Chdir(t.TempDir())
	cfg := writeStore(t)

	t.Setenv("CROW_TOKEN", "unrelated")
	_, err := load(t, "--config", cfg, "--server", "floe")
	assert.ErrorContains(t, err, "crow server login floe")

	got, err := load(t, "--config", cfg, "--server", "work")
	require.NoError(t, err)
	assert.Equal(t, "work-token", got.token, "the stored token wins over CROW_TOKEN")
}
