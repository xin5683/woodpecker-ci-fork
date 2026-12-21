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

package mcp

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFallbackSingleInstanceFromServerAndToken(t *testing.T) {
	cfg, err := loadConfig(filepath.Join(t.TempDir(), "missing.yaml"), "https://ci.example.com", "x", io.Discard)
	require.NoError(t, err)
	require.Len(t, cfg.Instances, 1)
	assert.Equal(t, "ci.example.com", cfg.Instances[0].Name)
}

func TestConfigFileWinsOverServerAndToken(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mcp.yaml")
	require.NoError(t, os.WriteFile(p, []byte("instances:\n  - name: a\n    url: https://a\n    token_env: X\n"), 0o600))
	cfg, err := loadConfig(p, "https://ci.example.com", "x", io.Discard)
	require.NoError(t, err)
	assert.Equal(t, "a", cfg.Instances[0].Name)
}

func TestNoConfigAndNoServerIsError(t *testing.T) {
	_, err := loadConfig(filepath.Join(t.TempDir(), "missing.yaml"), "", "", io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing.yaml")
}

func TestLinterConfinedToRoot(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".crow"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".crow", "a.yaml"), []byte("when:\n  - event: push\nsteps:\n  - name: x\n    image: alpine\n"), 0o600))
	secret := filepath.Join(t.TempDir(), "secret.yaml")
	require.NoError(t, os.WriteFile(secret, []byte("x: [unclosed\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0o600))

	lint := confinedLinter(root)

	report, err := lint(t.Context(), []string{".crow/"})
	require.NoError(t, err, report)
	assert.Contains(t, report, "valid")

	for _, bad := range []string{secret, "../" + filepath.Base(filepath.Dir(secret)) + "/secret.yaml", "notes.txt"} {
		_, err := lint(t.Context(), []string{bad})
		require.Error(t, err, bad)
	}
}

func TestServersWithoutTokenAreSkipped(t *testing.T) {
	p := filepath.Join(t.TempDir(), "instances.yaml")
	require.NoError(t, os.WriteFile(p, []byte("instances:\n  - name: a\n    url: https://a\n    token_env: X\n  - name: b\n    url: https://b\n"), 0o600))
	var warn bytes.Buffer
	cfg, err := loadConfig(p, "", "", &warn)
	require.NoError(t, err)
	require.Len(t, cfg.Instances, 1)
	assert.Equal(t, "a", cfg.Instances[0].Name)
	assert.Contains(t, warn.String(), `skipping server "b"`)
}

func TestServerNameWithoutInstancesIsError(t *testing.T) {
	_, err := loadConfig(filepath.Join(t.TempDir(), "missing.yaml"), "work", "x", io.Discard)
	assert.ErrorContains(t, err, `"work" is not a URL`)
}
