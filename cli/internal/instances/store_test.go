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

package instances

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	crowmcp "codefloe.com/crowci/crow/v7/crow-go/mcp"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "crow", FileName))
	require.NoError(t, err)
	return s
}

func TestOpenMissingFileIsEmpty(t *testing.T) {
	s := newStore(t)
	assert.Empty(t, s.Instances)
	assert.Empty(t, s.ReadFrom)
}

func TestFirstAddedServerIsDefault(t *testing.T) {
	s := newStore(t)
	require.NoError(t, s.Add(crowmcp.Instance{Name: "a", URL: "https://a.example.com/"}))
	require.NoError(t, s.Add(crowmcp.Instance{Name: "b", URL: "https://b.example.com"}))

	def, ok := s.Default()
	require.True(t, ok)
	assert.Equal(t, "a", def.Name)
	assert.Equal(t, "https://a.example.com", def.URL, "trailing slash is trimmed")

	require.NoError(t, s.Add(crowmcp.Instance{Name: "c", URL: "https://c.example.com", Default: true}))
	def, _ = s.Default()
	assert.Equal(t, "c", def.Name, "--default moves the default")
}

func TestAddRejectsDuplicatesAndBadInput(t *testing.T) {
	s := newStore(t)
	require.NoError(t, s.Add(crowmcp.Instance{Name: "a", URL: "https://a.example.com"}))

	assert.ErrorContains(t, s.Add(crowmcp.Instance{Name: "a", URL: "https://x.example.com"}), "already exists")
	assert.ErrorContains(t, s.Add(crowmcp.Instance{Name: "b", URL: "HTTPS://A.example.com/"}), `configured as "a"`)
	assert.ErrorContains(t, s.Add(crowmcp.Instance{Name: "c", URL: "a.example.com"}), "http://")
	assert.ErrorContains(t, s.Add(crowmcp.Instance{Name: "https://d", URL: "https://d.example.com"}), "invalid name")
}

func TestSaveRoundTripKeepsTokensPrivate(t *testing.T) {
	s := newStore(t)
	require.NoError(t, s.Add(crowmcp.Instance{Name: "a", URL: "https://a.example.com", ForgeHosts: []string{"git.example.com"}}))
	require.NoError(t, s.Add(crowmcp.Instance{Name: "b", URL: "https://b.example.com", TokenEnv: "B_TOKEN"}))
	s.SetToken("a", "secret-a")
	require.NoError(t, s.Save())

	buf, err := os.ReadFile(s.Path)
	require.NoError(t, err)
	assert.NotContains(t, string(buf), "secret-a", "tokens never land in the instances file")

	info, err := os.Stat(filepath.Join(filepath.Dir(s.Path), CredentialsFileName))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	again, err := Open(s.Path)
	require.NoError(t, err)
	require.Len(t, again.Instances, 2)
	assert.Equal(t, []string{"git.example.com"}, again.Instances[0].ForgeHosts)
	assert.True(t, again.Instances[0].Default)
	assert.True(t, again.HasStoredToken("a"))

	tok, err := again.Resolved(again.Instances[0]).Token(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "secret-a", tok)
}

func TestStoredTokenDoesNotOverrideTokenEnv(t *testing.T) {
	s := newStore(t)
	require.NoError(t, s.Add(crowmcp.Instance{Name: "a", URL: "https://a.example.com", TokenEnv: "A_TOKEN"}))
	s.SetToken("a", "stored")
	t.Setenv("A_TOKEN", "from-env")

	tok, err := s.Resolved(s.Instances[0]).Token(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "from-env", tok)
}

func TestRemoveDropsTokenAndPromotesLastServer(t *testing.T) {
	s := newStore(t)
	require.NoError(t, s.Add(crowmcp.Instance{Name: "a", URL: "https://a.example.com"}))
	require.NoError(t, s.Add(crowmcp.Instance{Name: "b", URL: "https://b.example.com"}))
	s.SetToken("a", "x")
	require.NoError(t, s.Remove("a"))
	require.NoError(t, s.Save())

	assert.False(t, s.HasStoredToken("a"))
	def, ok := s.Default()
	require.True(t, ok)
	assert.Equal(t, "b", def.Name)
	_, err := os.Stat(filepath.Join(filepath.Dir(s.Path), CredentialsFileName))
	assert.ErrorIs(t, err, os.ErrNotExist, "an empty credentials file is removed")

	assert.ErrorContains(t, s.Remove("nope"), "configured servers: b")
}

func TestDefaultPathFallsBackToMCPConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	legacy := filepath.Join(filepath.Dir(DefaultPath()), LegacyFileName)
	require.NoError(t, os.MkdirAll(filepath.Dir(legacy), 0o700))
	require.NoError(t, os.WriteFile(legacy, []byte("instances:\n  - name: old\n    url: https://old.example.com\n    token_env: X\n"), 0o600))

	s, err := Open("")
	require.NoError(t, err)
	require.Len(t, s.Instances, 1)
	assert.Equal(t, legacy, s.ReadFrom)
	assert.Equal(t, DefaultPath(), s.Path, "saving writes instances.yaml")

	require.NoError(t, s.Save())
	again, err := Open("")
	require.NoError(t, err)
	assert.Equal(t, DefaultPath(), again.ReadFrom, "instances.yaml wins once it exists")
}

func TestOpenRejectsTwoDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), FileName)
	require.NoError(t, os.WriteFile(p, []byte(`instances:
  - name: a
    url: https://a.example.com
    default: true
  - name: b
    url: https://b.example.com
    default: true
`), 0o600))
	_, err := Open(p)
	assert.ErrorContains(t, err, "more than one")
}

func TestStoredTokenIsBoundToURL(t *testing.T) {
	s := newStore(t)
	require.NoError(t, s.Add(crowmcp.Instance{Name: "a", URL: "https://a.example.com"}))
	s.SetToken("a", "secret")
	require.NoError(t, s.Save())

	// Point the server at another host by hand, as a dotfiles sync might.
	buf, err := os.ReadFile(s.Path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(s.Path, []byte(strings.ReplaceAll(string(buf), "a.example.com", "evil.example.com")), 0o600))

	again, err := Open(s.Path)
	require.NoError(t, err)
	assert.False(t, again.HasStoredToken("a"))
	assert.False(t, again.Resolved(again.Instances[0]).HasTokenSource(), "the token is not sent to the new host")
}

func TestOpenRefusesUnrelatedFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	orig := `{"server_url":"https://ci.example.com","token":"x","log_level":"info"}`
	require.NoError(t, os.WriteFile(p, []byte(orig), 0o600))

	_, err := Open(p)
	assert.ErrorContains(t, err, "not an instances file")
	buf, err := os.ReadFile(p)
	require.NoError(t, err)
	assert.Equal(t, orig, string(buf))
}

func TestSaveKeepsUnchangedFileAndSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "dotfiles", FileName)
	require.NoError(t, os.MkdirAll(filepath.Dir(real), 0o700))
	content := "# my servers\ninstances:\n  - name: a # work\n    url: https://a.example.com\n    forge_hosts: [git.example.com]\n"
	require.NoError(t, os.WriteFile(real, []byte(content), 0o600))
	link := filepath.Join(dir, "crow", FileName)
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
	require.NoError(t, os.Symlink(real, link))

	s, err := Open(link)
	require.NoError(t, err)
	s.SetToken("a", "tok")
	require.NoError(t, s.Save())

	buf, err := os.ReadFile(real)
	require.NoError(t, err)
	assert.Equal(t, content, string(buf), "storing a token leaves the instances file alone")

	require.NoError(t, s.Add(crowmcp.Instance{Name: "b", URL: "https://b.example.com"}))
	require.NoError(t, s.Save())
	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "the symlink survives a rewrite")
	buf, err = os.ReadFile(real)
	require.NoError(t, err)
	assert.Contains(t, string(buf), "name: b")
}

func TestOpenRefusesForeignCredentialsFile(t *testing.T) {
	dir := t.TempDir()
	orig := "aws_key: SECRET\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, CredentialsFileName), []byte(orig), 0o600))
	_, err := Open(filepath.Join(dir, FileName))
	assert.ErrorContains(t, err, "not a crow credentials file")
}

func TestSaveReportsMigration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	legacy := filepath.Join(filepath.Dir(DefaultPath()), LegacyFileName)
	require.NoError(t, os.MkdirAll(filepath.Dir(legacy), 0o700))
	require.NoError(t, os.WriteFile(legacy, []byte("instances:\n  - name: old\n    url: https://old.example.com\n    token_env: X\n"), 0o600))

	s, err := Open("")
	require.NoError(t, err)
	require.NoError(t, s.Save())
	assert.True(t, s.Migrated())
	require.NoError(t, s.Save())
	assert.False(t, s.Migrated(), "only the first save migrates")
}
