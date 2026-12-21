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

package metadata

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEnvironCIWorkspace(t *testing.T) {
	testCases := []struct {
		name     string
		forgeURL string
		want     string
	}{
		{
			name:     "https forge url",
			forgeURL: "https://git.example.com/john-doe/my-repo",
			want:     "/crow/src/git.example.com/john-doe/my-repo",
		},
		{
			name:     "empty forge url falls back to src",
			forgeURL: "",
			want:     "/crow/src",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m := &Metadata{Repo: Repo{ForgeURL: tc.forgeURL}}
			env := m.Environ()
			assert.Equal(t, tc.want, env["CI_WORKSPACE"])
		})
	}
}

func TestEnvironCapsFreeText(t *testing.T) {
	oversized := strings.Repeat("a", 181262)
	m := Metadata{
		Curr: Pipeline{
			Event:  EventPull,
			Title:  oversized,
			Commit: Commit{Message: oversized},
		},
		Prev: Pipeline{Commit: Commit{Message: oversized}},
	}

	env := m.Environ()

	for _, key := range []string{"CI_COMMIT_MESSAGE", "CI_COMMIT_PULL_REQUEST_TITLE", "CI_PREV_COMMIT_MESSAGE"} {
		assert.Len(t, env[key], maxFreeTextEnvBytes, key)
	}
}

func TestEnvironKeepsShortFreeText(t *testing.T) {
	m := Metadata{
		Curr: Pipeline{Commit: Commit{Message: "fix: short message"}},
		Prev: Pipeline{Commit: Commit{Message: "fix: previous message"}},
	}

	env := m.Environ()

	assert.Equal(t, "fix: short message", env["CI_COMMIT_MESSAGE"])
	assert.Equal(t, "fix: previous message", env["CI_PREV_COMMIT_MESSAGE"])
}

func TestTruncateUTF8(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "ascii", input: "abcdef", want: "abcd"},
		{name: "cut falls inside a three byte rune", input: "abc€def", want: "abc"},
		{name: "cut falls on a rune boundary", input: "a€def", want: "a€"},
		{name: "invalid bytes stay bounded", input: "\x80\x80\x80\x80\x80\x80", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := truncateUTF8(tt.input, 4)
			assert.Equal(t, tt.want, got)
			assert.LessOrEqual(t, len(got), 4)
		})
	}
}
