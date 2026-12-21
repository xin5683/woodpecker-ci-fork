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
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/internal/instances"
)

const goodToken = "good-token"

func fakeCrow(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/forges":
			_, _ = w.Write([]byte(`[{"id":1,"type":"forgejo","url":"https://codefloe.com"}]`))
		case "/api/v1/user":
			if r.Header.Get("Authorization") != "Bearer "+goodToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"id":1,"login":"octocat"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func run(t *testing.T, config string, args ...string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	app := &cli.Command{
		Name: "crow",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "config"},
			&cli.StringFlag{Name: "server", Aliases: []string{"s"}},
			&cli.BoolFlag{Name: "skip-verify"},
		},
		Commands:  []*cli.Command{NewCommand()},
		Writer:    &out,
		ErrWriter: &errOut,
	}
	argv := []string{"crow", "--config", config}
	if len(args) > 0 && args[0] == "-s" {
		argv = append(argv, args[:2]...)
		args = args[2:]
	}
	err := app.Run(t.Context(), append(append(argv, "server"), args...))
	return out.String() + errOut.String(), err
}

func TestAddLoginList(t *testing.T) {
	srv := fakeCrow(t)
	config := filepath.Join(t.TempDir(), instances.FileName)

	out, err := run(t, config, "add", "floe", srv.URL)
	require.NoError(t, err)
	assert.Contains(t, out, "as the default")
	assert.Contains(t, out, "Forge hosts: codefloe.com")
	assert.Contains(t, out, "crow server login floe")

	_, err = run(t, config, "login", "--token", "wrong")
	assert.ErrorContains(t, err, "token rejected")

	out, err = run(t, config, "login", "--token", goodToken)
	require.NoError(t, err)
	assert.Contains(t, out, "as octocat")

	out, err = run(t, config, "ls", "-o", "json")
	require.NoError(t, err)
	var rows []serverRow
	require.NoError(t, json.Unmarshal([]byte(out), &rows))
	require.Len(t, rows, 1)
	assert.Equal(t, serverRow{Name: "floe", URL: srv.URL, ForgeHosts: []string{"codefloe.com"}, Default: true, Token: "stored"}, rows[0])

	_, err = run(t, config, "logout")
	require.NoError(t, err)
	out, err = run(t, config, "ls")
	require.NoError(t, err)
	assert.Contains(t, out, "floe (default)")
	assert.Contains(t, out, "none")
}

func TestAddWithExplicitForgeHostsSkipsDetection(t *testing.T) {
	config := filepath.Join(t.TempDir(), instances.FileName)
	// Nothing listens on this address; detection would fail.
	out, err := run(t, config, "add", "work", "http://127.0.0.1:1", "--forge-host", "git.work.example", "--token-env", "WORK_TOKEN")
	require.NoError(t, err)
	assert.NotContains(t, out, "warning")
	assert.NotContains(t, out, "login")

	_, err = run(t, config, "login", "work", "--token", "x")
	assert.ErrorContains(t, err, "env WORK_TOKEN")
}

func TestAddWarnsWhenDetectionFails(t *testing.T) {
	config := filepath.Join(t.TempDir(), instances.FileName)
	out, err := run(t, config, "add", "work", "http://127.0.0.1:1")
	require.NoError(t, err)
	assert.Contains(t, out, "could not detect")
	assert.Contains(t, out, "crow server refresh work")
}

func TestSetDefaultAndRemove(t *testing.T) {
	config := filepath.Join(t.TempDir(), instances.FileName)
	for _, args := range [][]string{
		{"add", "a", "https://a.example.com", "--no-detect"},
		{"add", "b", "https://b.example.com", "--no-detect"},
		{"set-default", "b"},
	} {
		_, err := run(t, config, args...)
		require.NoError(t, err)
	}
	store, err := instances.Open(config)
	require.NoError(t, err)
	def, _ := store.Default()
	assert.Equal(t, "b", def.Name)

	_, err = run(t, config, "rm", "b")
	assert.ErrorContains(t, err, "--force", "non-interactive removal needs --force")

	_, err = run(t, config, "rm", "-f", "b")
	require.NoError(t, err)
	store, err = instances.Open(config)
	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, store.Names())
}

func TestLoginUsesGlobalServerFlag(t *testing.T) {
	srv := fakeCrow(t)
	config := filepath.Join(t.TempDir(), instances.FileName)
	_, err := run(t, config, "add", "a", "https://a.example.com", "--no-detect")
	require.NoError(t, err)
	_, err = run(t, config, "add", "b", srv.URL, "--no-detect")
	require.NoError(t, err)

	_, err = run(t, config, "-s", "b", "login", "--token", goodToken)
	require.NoError(t, err)

	store, err := instances.Open(config)
	require.NoError(t, err)
	assert.True(t, store.HasStoredToken("b"))
	assert.False(t, store.HasStoredToken("a"))
}

func TestRefreshKeepsManualForgeHosts(t *testing.T) {
	srv := fakeCrow(t)
	config := filepath.Join(t.TempDir(), instances.FileName)
	_, err := run(t, config, "add", "floe", srv.URL, "--forge-host", "git.internal.example")
	require.NoError(t, err)
	_, err = run(t, config, "add", "down", "http://127.0.0.1:1", "--no-detect")
	require.NoError(t, err)

	out, err := run(t, config, "refresh")
	require.ErrorContains(t, err, `server "down"`, "a failing server is reported")
	assert.Contains(t, out, "floe: git.internal.example, codefloe.com")

	store, err := instances.Open(config)
	require.NoError(t, err)
	floe, _ := store.Get("floe")
	assert.Equal(t, []string{"git.internal.example", "codefloe.com"}, floe.ForgeHosts, "the reachable server is saved")
}

func TestLoginIgnoresUnconfiguredServerURL(t *testing.T) {
	srv := fakeCrow(t)
	config := filepath.Join(t.TempDir(), instances.FileName)
	_, err := run(t, config, "add", "floe", srv.URL, "--no-detect")
	require.NoError(t, err)

	_, err = run(t, config, "-s", "https://old.example.com", "login", "--token", goodToken)
	require.NoError(t, err)
	store, err := instances.Open(config)
	require.NoError(t, err)
	assert.True(t, store.HasStoredToken("floe"))
}
