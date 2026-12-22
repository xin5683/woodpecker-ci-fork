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

package pluginregistry_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/shared/pluginregistry"
)

const validManifest = `
version: 1
name: docker-buildx
description: Build multi-arch container images with buildx.
categories: [build]
settings:
  repo:
    type: string
    required: true
  tags:
    type: [string, array]
    items: {type: string}
    aliases: [tag]
  logins:
    type: array
    items:
      type: object
      properties:
        password: {type: string, secret: true}
outputs:
  digest:
    description: Digest of the pushed image.
`

func TestParseManifest(t *testing.T) {
	m, err := pluginregistry.ParseManifest([]byte(validManifest))
	require.NoError(t, err)
	assert.Equal(t, "docker-buildx", m.Name)
	assert.Equal(t, pluginregistry.Types{"string", "array"}, m.Settings["tags"].Type)
	assert.True(t, m.Settings["logins"].Items.Properties["password"].Secret)
	assert.Contains(t, m.Outputs, "digest")

	for _, spelling := range []string{"tag", "TAGS", "tags", "Tag"} {
		ref, ok := m.LookupSetting(spelling)
		assert.True(t, ok, spelling)
		assert.Equal(t, "tags", ref.Name)
	}
	ref, ok := m.LookupSetting("skip-verify")
	assert.False(t, ok)
	assert.Nil(t, ref.Setting)
	assert.Equal(t, []string{"logins", "repo", "tags"}, m.SettingNames())
}

func TestParseManifestInvalid(t *testing.T) {
	cases := map[string]string{
		"missing name":       "version: 1\n",
		"future version":     "version: 2\nname: x\n",
		"unknown field":      "version: 1\nname: x\nsetings: {}\n",
		"unknown type":       "version: 1\nname: x\nsettings:\n  a: {type: text}\n",
		"invalid output key": "version: 1\nname: x\noutputs:\n  1st: {}\n",
		"colliding names":    "version: 1\nname: x\nsettings:\n  skip_tags: {}\n  skip-tags: {}\n",
		"colliding alias":    "version: 1\nname: x\nsettings:\n  tags: {}\n  list: {aliases: [TAGS]}\n",
		"not yaml":           "version: [1\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := pluginregistry.ParseManifest([]byte(src))
			assert.Error(t, err)
		})
	}
}

func TestParseManifestAliases(t *testing.T) {
	m, err := pluginregistry.ParseManifest([]byte(`
version: 1
name: x
settings:
  tags:
    aliases: [tag, {name: tag_list, deprecated: Use tags.}]
  creds:
    type: object
    properties:
      a-b: {type: string}
      a_b: {type: string}
`))
	require.NoError(t, err, "nested keys reach the plugin as JSON and may differ only in punctuation")

	ref, ok := m.LookupSetting("tag")
	require.True(t, ok)
	assert.Equal(t, "tags", ref.Name)
	assert.Equal(t, &pluginregistry.Alias{Name: "tag"}, ref.Alias)

	ref, ok = m.LookupSetting("tag-list")
	require.True(t, ok)
	assert.Equal(t, "Use tags.", ref.Alias.Deprecated)

	ref, ok = m.LookupSetting("TAGS")
	require.True(t, ok)
	assert.Nil(t, ref.Alias)

	out, err := json.Marshal(m.Settings["tags"].Aliases)
	require.NoError(t, err)
	assert.JSONEq(t, `["tag", {"name": "tag_list", "deprecated": "Use tags."}]`, string(out))
}

func TestManifestSchemaIsJSON(t *testing.T) {
	assert.Contains(t, string(pluginregistry.ManifestSchema()), `"$schema"`)
}

const testIndex = `{
  "version": 1,
  "plugins": [
    {"name": "alpine", "image": "alpine", "manifest": {"version": 1, "name": "alpine"}},
    {"name": "buildx", "image": "codefloe.com/crow-plugins/docker-buildx", "official": true,
     "manifest": {"version": 1, "name": "docker-buildx", "settings": {"repo": {"required": true}}}},
    {"name": "broken", "image": "example/broken", "manifest": {"version": 1}},
    {"name": "bare", "image": "example/bare"}
  ]
}`

func TestParseIndex(t *testing.T) {
	idx, err := pluginregistry.ParseIndex([]byte(testIndex))
	require.NoError(t, err)
	assert.Len(t, idx.Plugins, 4)
	require.Len(t, idx.Problems, 1)
	assert.Contains(t, idx.Problems[0], "example/broken")

	assert.NotNil(t, idx.Manifest("alpine:3.20"))
	assert.NotNil(t, idx.Manifest("docker.io/library/alpine"))
	assert.NotNil(t, idx.Manifest("codefloe.com/crow-plugins/docker-buildx:2.7.1"))
	assert.True(t, idx.Lookup("codefloe.com/crow-plugins/docker-buildx").Official)
	assert.Nil(t, idx.Manifest("example/broken:1"))
	assert.NotNil(t, idx.Lookup("example/broken:1"))
	assert.Nil(t, idx.Manifest("example/bare"))
	assert.Nil(t, idx.Manifest("other/image"))
	assert.Nil(t, idx.Manifest("${PLUGIN_IMAGE}"))

	var nilIndex *pluginregistry.Index
	assert.Nil(t, nilIndex.Manifest("alpine"))
}

func TestParseIndexIsLenient(t *testing.T) {
	idx, err := pluginregistry.ParseIndex([]byte(`{"version": 1, "plugins": [
    {"name": "future", "image": "example/future", "future_field": true,
     "manifest": {"version": 1, "name": "future", "added_later": {"x": 1},
       "settings": {"repo": {"type": "uri", "required": true, "since": "2.0"}}}}]}`))
	require.NoError(t, err)
	assert.Empty(t, idx.Problems)
	m := idx.Manifest("example/future")
	require.NotNil(t, m, "fields from a later Crow release do not drop the manifest")
	assert.True(t, m.Settings["repo"].Required)
}

func TestParseIndexDropsBadEntries(t *testing.T) {
	idx, err := pluginregistry.ParseIndex([]byte(`{"version": 1, "plugins": [
    {"name": "first", "image": "example/dup"},
    {"name": "second", "image": "docker.io/example/dup:2"},
    {"name": "upper", "image": "Example/Upper"},
    {"name": "collide", "image": "example/c", "manifest": {"version": 1, "name": "c", "settings": {"a_b": {}, "a-b": {}}}}]}`))
	require.NoError(t, err)
	require.Len(t, idx.Problems, 3, "%v", idx.Problems)
	assert.Contains(t, idx.Problems[0], "listed twice")
	assert.Contains(t, idx.Problems[1], "not a valid image name")
	assert.Contains(t, idx.Problems[2], "name the same setting")
	assert.Equal(t, "first", idx.Lookup("example/dup").Name)
	assert.Nil(t, idx.Lookup("Example/Upper"))
}

func TestIndexImageMatching(t *testing.T) {
	idx, err := pluginregistry.ParseIndex([]byte(`{"version": 1, "plugins": [
    {"name": "local", "image": "registry.example.com:5000/team/plugin", "manifest": {"version": 1, "name": "local"}},
    {"name": "hub", "image": "docker.io/library/alpine", "manifest": {"version": 1, "name": "hub"}}]}`))
	require.NoError(t, err)

	for image, want := range map[string]string{
		"registry.example.com:5000/team/plugin":                                   "local",
		"registry.example.com:5000/team/plugin:1.2":                               "local",
		"registry.example.com:5000/team/plugin@sha256:" + strings.Repeat("a", 64): "local",
		"registry.example.com/team/plugin":                                        "",
		"alpine":                                                                  "hub",
		"library/alpine:3":                                                        "hub",
		"docker.io/alpine":                                                        "hub",
		"index.docker.io/library/alpine":                                          "hub",
		"ALPINE":                                                                  "",
		"":                                                                        "",
	} {
		got := ""
		if e := idx.Lookup(image); e != nil {
			got = e.Name
		}
		assert.Equal(t, want, got, image)
	}
}

func TestLoadIndexLimits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"version": 1, "plugins": [], "pad": "`))
		_, _ = w.Write(bytes.Repeat([]byte("x"), 32<<20))
		_, _ = w.Write([]byte(`"}`))
	}))
	defer srv.Close()

	_, err := pluginregistry.LoadIndex(t.Context(), srv.Client(), srv.URL+"/missing")
	assert.ErrorContains(t, err, "404")
	_, err = pluginregistry.LoadIndex(t.Context(), srv.Client(), srv.URL+"/big")
	assert.ErrorContains(t, err, "larger than 32 MiB")
}

func TestParseIndexVersion(t *testing.T) {
	_, err := pluginregistry.ParseIndex([]byte(`{"version": 2, "plugins": []}`))
	assert.ErrorContains(t, err, "unsupported plugin index version 2")
}

func TestLoadIndexFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.json")
	require.NoError(t, os.WriteFile(path, []byte(testIndex), 0o600))
	idx, err := pluginregistry.LoadIndex(t.Context(), nil, path)
	require.NoError(t, err)
	assert.Len(t, idx.Plugins, 4)
}

func TestRegistryRefresh(t *testing.T) {
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if fail.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(testIndex))
	}))
	defer srv.Close()

	r := pluginregistry.NewRegistry(srv.URL, srv.Client())
	assert.Nil(t, r.Manifest("alpine"), "nothing is known before the first load")

	require.NoError(t, r.Refresh(t.Context()))
	assert.NotNil(t, r.Manifest("alpine"))

	fail.Store(true)
	assert.ErrorContains(t, r.Refresh(t.Context()), "502")
	assert.NotNil(t, r.Manifest("alpine"), "a failed refresh keeps the previous index")

	var nilRegistry *pluginregistry.Registry
	assert.Nil(t, nilRegistry.Manifest("alpine"))
}
