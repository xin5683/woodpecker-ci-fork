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

package user

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUserAddForgeAccount(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantRemoteID string
		wantForgeID  string
		wantErr      string
	}{
		{name: "no forge account"},
		{name: "main forge", args: []string{"--forge-remote-id", "42"}, wantRemoteID: `"42"`},
		{name: "other forge", args: []string{"--forge-remote-id", "42", "--forge-id", "2"}, wantRemoteID: `"42"`, wantForgeID: `2`},
		{name: "forge without remote id", args: []string{"--forge-id", "2"}, wantErr: "--forge-id requires --forge-remote-id"},
		{name: "empty remote id", args: []string{"--forge-remote-id", ""}, wantErr: "--forge-remote-id must not be empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var posted map[string]json.RawMessage
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/api/v1/users", r.URL.Path)
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&posted))
				_, _ = io.WriteString(w, `{"id":7,"login":"alice"}`)
			}))
			defer ts.Close()

			args := append([]string{"root", "--server", ts.URL, "--token", "t", "add"}, tt.args...)
			err := newTestRoot(newUserAddCmd()).Run(t.Context(), append(args, "alice"))
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				assert.Nil(t, posted, "validation must fail before any API call")
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, `"alice"`, string(posted["login"]))
			assert.Equal(t, tt.wantRemoteID, string(posted["forge_remote_id"]))
			assert.Equal(t, tt.wantForgeID, string(posted["forge_id"]))
		})
	}
}
