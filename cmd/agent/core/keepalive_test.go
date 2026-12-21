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

package core

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc/keepalive"
)

func parseKeepalive(t *testing.T, args ...string) keepalive.ClientParameters {
	t.Helper()
	var got keepalive.ClientParameters
	cmd := &cli.Command{
		Flags: flags,
		Action: func(_ context.Context, c *cli.Command) error {
			got = keepaliveParams(c)
			return nil
		},
	}
	require.NoError(t, cmd.Run(t.Context(), append([]string{"crow-agent"}, args...)))
	return got
}

func TestKeepaliveParams(t *testing.T) {
	for _, name := range []string{"WOODPECKER_KEEPALIVE_TIME", "CROW_KEEPALIVE_TIME", "WOODPECKER_KEEPALIVE_TIMEOUT", "CROW_KEEPALIVE_TIMEOUT"} {
		t.Setenv(name, "")
	}

	t.Run("defaults", func(t *testing.T) {
		got := parseKeepalive(t)
		assert.Equal(t, 30*time.Second, got.Time)
		assert.Equal(t, 20*time.Second, got.Timeout)
		assert.True(t, got.PermitWithoutStream)
	})

	t.Run("environment", func(t *testing.T) {
		t.Setenv("CROW_KEEPALIVE_TIME", "15s")
		t.Setenv("CROW_KEEPALIVE_TIMEOUT", "5s")
		got := parseKeepalive(t)
		assert.Equal(t, 15*time.Second, got.Time)
		assert.Equal(t, 5*time.Second, got.Timeout)
	})
}
