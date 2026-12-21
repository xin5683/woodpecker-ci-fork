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

package applink

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		base string
		link string
		want string
	}{
		{
			name: "disabled",
			link: "https://ci.example.com/repos/34/pipeline/12700",
			want: "https://ci.example.com/repos/34/pipeline/12700",
		},
		{
			name: "pipeline",
			base: DefaultBase,
			link: "https://ci.example.com/repos/34/pipeline/12700",
			want: "https://crowci.com/o/#u=https%3A%2F%2Fci.example.com%2Frepos%2F34%2Fpipeline%2F12700",
		},
		{
			name: "line with sub path",
			base: "https://links.example.org/o/",
			link: "https://example.org/crow/repos/34/pipeline/12700/6#L54",
			want: "https://links.example.org/o/#u=https%3A%2F%2Fexample.org%2Fcrow%2Frepos%2F34%2Fpipeline%2F12700%2F6%23L54",
		},
		{
			name: "relative link",
			base: DefaultBase,
			link: "/repos/34",
			want: "/repos/34",
		},
		{
			name: "other scheme",
			base: DefaultBase,
			link: "javascript:alert(1)",
			want: "javascript:alert(1)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, Wrap(tt.base, tt.link))
		})
	}
}

func TestWrapRoundTrips(t *testing.T) {
	t.Parallel()

	link := "https://example.org/crow/repos/34/pipeline/12700/6#L54"
	wrapped, err := url.Parse(Wrap(DefaultBase, link))
	require.NoError(t, err)
	values, err := url.ParseQuery(wrapped.Fragment)
	require.NoError(t, err)
	assert.Equal(t, link, values.Get("u"))
	assert.Equal(t, "crowci.com", wrapped.Host)
}
