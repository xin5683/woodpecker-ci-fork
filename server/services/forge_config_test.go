// Copyright 2026 Crow CI Authors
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

package services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
)

func TestParseForgeEnvVarsCancelSecret(t *testing.T) {
	t.Run("unset leaves cancel requests off", func(t *testing.T) {
		t.Setenv("CROW_FORGE_ARBINEL_TYPE", "forgejo")
		config, err := parseForgeEnvVars("arbinel")
		require.NoError(t, err)
		forge := &model.Forge{AdditionalOptions: config.AdditionalOptions}
		assert.Empty(t, forge.CancelSecret())
	})

	t.Run("from the variable", func(t *testing.T) {
		t.Setenv("CROW_FORGE_ARBINEL_TYPE", "forgejo")
		t.Setenv("CROW_FORGE_ARBINEL_CANCEL_SECRET", " 0123456789abcdef ")
		config, err := parseForgeEnvVars("arbinel")
		require.NoError(t, err)
		forge := &model.Forge{AdditionalOptions: config.AdditionalOptions}
		assert.Equal(t, "0123456789abcdef", forge.CancelSecret())
	})

	t.Run("from a file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "secret")
		require.NoError(t, os.WriteFile(path, []byte("fedcba9876543210\n"), 0o600))
		t.Setenv("CROW_FORGE_ARBINEL_TYPE", "forgejo")
		t.Setenv("CROW_FORGE_ARBINEL_CANCEL_SECRET_FILE", path)
		config, err := parseForgeEnvVars("arbinel")
		require.NoError(t, err)
		forge := &model.Forge{AdditionalOptions: config.AdditionalOptions}
		assert.Equal(t, "fedcba9876543210", forge.CancelSecret())
	})

	t.Run("a short secret is refused", func(t *testing.T) {
		t.Setenv("CROW_FORGE_ARBINEL_TYPE", "forgejo")
		t.Setenv("CROW_FORGE_ARBINEL_CANCEL_SECRET", "short")
		_, err := parseForgeEnvVars("arbinel")
		assert.ErrorContains(t, err, "CANCEL_SECRET")
	})
}
