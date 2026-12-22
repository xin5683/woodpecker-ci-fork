// Copyright 2026 Crow Authors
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

package exec

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/linter"
)

func TestPluginIndexFlagLoadsOnce(t *testing.T) {
	index := filepath.Join(t.TempDir(), "index.json")
	require.NoError(t, os.WriteFile(index, []byte(`{"version": 1, "plugins": [
  {"name": "demo", "image": "example/demo", "manifest": {"version": 1, "name": "demo"}}]}`), 0o600))

	var first, second linter.ManifestResolver
	cmd := &cli.Command{
		Name:  "exec",
		Flags: flags,
		Action: func(ctx context.Context, c *cli.Command) error {
			first = pluginManifests(ctx, c)
			// A second workflow or matrix axis gets the same index, even if
			// the file changed in between.
			require.NoError(t, os.Remove(index))
			second = pluginManifests(ctx, c)
			return nil
		},
	}
	require.NoError(t, cmd.Run(t.Context(), []string{"exec", "--plugin-index", index}))

	require.NotNil(t, first)
	assert.NotNil(t, first.Manifest("example/demo:1"))
	assert.Same(t, first, second)
}
