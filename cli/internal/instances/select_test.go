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
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	crowmcp "codefloe.com/crowci/crow/v7/crow-go/mcp"
)

type fakeRemotes []crowmcp.Remote

func (f fakeRemotes) Remotes(context.Context) ([]crowmcp.Remote, error) {
	if len(f) == 0 {
		return nil, errors.New("not a git checkout")
	}
	return f, nil
}

func twoServers(t *testing.T) *Store {
	t.Helper()
	s := newStore(t)
	require.NoError(t, s.Add(crowmcp.Instance{Name: "work", URL: "https://ci.work.example", ForgeHosts: []string{"git.work.example"}}))
	require.NoError(t, s.Add(crowmcp.Instance{Name: "floe", URL: "https://ci.codefloe.com", ForgeHosts: []string{"codefloe.com"}}))
	return s
}

func TestSelect(t *testing.T) {
	floeOrigin := fakeRemotes{{Name: "origin", Host: "codefloe.com", FullName: "crowci/crow"}}

	tests := []struct {
		name       string
		server     string
		remotes    fakeRemotes
		noDefault  bool
		wantName   string
		wantReason string
		wantRemote string
		wantNil    bool
		wantErr    string
	}{
		{name: "git remote wins over default", remotes: floeOrigin, wantName: "floe", wantReason: "git remote origin", wantRemote: "crowci/crow"},
		{name: "upstream before origin", remotes: fakeRemotes{
			{Name: "origin", Host: "codefloe.com", FullName: "me/crow"},
			{Name: "upstream", Host: "git.work.example", FullName: "team/crow"},
		}, wantName: "work", wantRemote: "team/crow"},
		{name: "unknown forge falls back to default", remotes: fakeRemotes{{Name: "origin", Host: "github.com", FullName: "a/b"}}, wantName: "work", wantReason: "default"},
		{name: "outside a checkout uses default", wantName: "work", wantReason: "default"},
		{name: "explicit name", server: "floe", wantName: "floe", wantReason: "--server name"},
		{name: "explicit name keeps matching remote", server: "floe", remotes: floeOrigin, wantName: "floe", wantRemote: "crowci/crow"},
		{name: "explicit name ignores other forge", server: "work", remotes: floeOrigin, wantName: "work"},
		{name: "configured url", server: "https://ci.codefloe.com/", wantName: "floe", wantReason: "--server url"},
		{name: "unconfigured url", server: "https://other.example", wantNil: true},
		{name: "unknown name", server: "nope", wantErr: "configured servers: work, floe"},
		{name: "ambiguous without default", noDefault: true, remotes: fakeRemotes{{Name: "origin", Host: "github.com", FullName: "a/b"}}, wantErr: "github.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := twoServers(t)
			if tt.noDefault {
				s.clearDefault()
			}
			sel, err := s.Select(t.Context(), tt.server, tt.remotes)
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			if tt.wantNil {
				assert.Nil(t, sel)
				return
			}
			require.NotNil(t, sel)
			assert.Equal(t, tt.wantName, sel.Instance.Name)
			assert.Contains(t, sel.Reason, tt.wantReason)
			if tt.wantRemote == "" {
				assert.Nil(t, sel.Remote)
			} else {
				require.NotNil(t, sel.Remote)
				assert.Equal(t, tt.wantRemote, sel.Remote.FullName)
			}
		})
	}
}

func TestSelectOnlyServerWithoutDefault(t *testing.T) {
	s := newStore(t)
	require.NoError(t, s.Add(crowmcp.Instance{Name: "only", URL: "https://ci.example.com"}))
	s.clearDefault()
	sel, err := s.Select(t.Context(), "", nil)
	require.NoError(t, err)
	assert.Equal(t, "only", sel.Instance.Name)
}

func TestSelectEmptyStore(t *testing.T) {
	sel, err := newStore(t).Select(t.Context(), "", nil)
	require.NoError(t, err)
	assert.Nil(t, sel)
}

func TestSelectAttachesStoredToken(t *testing.T) {
	s := twoServers(t)
	s.SetToken("floe", "tok")
	sel, err := s.Select(t.Context(), "floe", nil)
	require.NoError(t, err)
	tok, err := sel.Instance.Token(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "tok", tok)
}
