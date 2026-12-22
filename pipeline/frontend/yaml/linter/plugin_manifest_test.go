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

package linter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/errors"
	"codefloe.com/crowci/crow/v7/pipeline/errors/types"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/linter"
	"codefloe.com/crowci/crow/v7/shared/pluginregistry"
)

const testPluginIndex = `{
  "version": 1,
  "plugins": [
    {
      "name": "buildx",
      "image": "codefloe.com/crow-plugins/docker-buildx",
      "manifest": {
        "version": 1,
        "name": "docker-buildx",
        "settings": {
          "repo": {"type": "string", "required": true},
          "platforms": {"type": ["string", "array"], "default": "linux/amd64"},
          "dry_run": {"type": "boolean", "required": true, "default": false},
          "password": {"type": "string", "secret": true},
          "tags": {"type": ["string", "array"], "aliases": ["tag", {"name": "tag_list", "deprecated": "Use ` + "`tags`" + ` instead."}]},
          "tokens": {"type": "array", "secret": true, "items": {"type": "string"}},
          "creds": {"type": "object", "secret": true},
          "by": {"type": "string"},
          "auto_tag": {"type": "boolean", "deprecated": "Use ` + "`tags`" + ` instead."},
          "logins": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "registry": {"type": "string"},
                "password": {"type": "string", "secret": true}
              }
            }
          }
        },
        "outputs": {"digest": {"description": "Image digest."}}
      }
    },
    {
      "name": "passthrough",
      "image": "example/passthrough",
      "manifest": {"version": 1, "name": "passthrough", "additional_settings": true}
    }
  ]
}`

func lintWithIndex(t *testing.T, src string) []*types.PipelineError {
	t.Helper()
	idx, err := pluginregistry.ParseIndex([]byte(testPluginIndex))
	require.NoError(t, err)
	require.Empty(t, idx.Problems)

	conf, err := yaml.ParseString(src)
	require.NoError(t, err)
	lintErr := linter.New(linter.WithPluginManifests(idx)).Lint([]*linter.WorkflowConfig{{File: "test.yaml", RawConfig: src, Workflow: conf}})
	return errors.GetPipelineErrors(lintErr)
}

// manifestFindings keeps the findings that come from manifest checks.
func manifestFindings(errs []*types.PipelineError) map[string]string {
	found := map[string]string{}
	for _, e := range errs {
		data, _ := e.Data.(*errors.LinterErrorData)
		if data == nil || !e.IsWarning {
			continue
		}
		found[data.Field] = e.Message
	}
	return found
}

func TestLintPluginManifest(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want map[string]string
	}{
		{
			name: "valid settings in any spelling",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx:2.7.1
    settings:
      repo: example/app
      dry-run: true
      tag: latest
      password:
        from_secret: registry_password
`,
			want: map[string]string{},
		},
		{
			name: "unknown setting with suggestion",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      repo: example/app
      platfrms: linux/arm64
`,
			want: map[string]string{
				"steps.build.settings.platfrms": "`platfrms` is not a setting of the `docker-buildx` plugin. Did you mean `platforms`?",
			},
		},
		{
			name: "missing required setting",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx@sha256:0000000000000000000000000000000000000000000000000000000000000000
    settings:
      tags: latest
`,
			want: map[string]string{
				"steps.build.settings": "The `docker-buildx` plugin requires the setting `repo`.",
			},
		},
		{
			name: "secret as plain text",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      repo: example/app
      password: hunter2
      logins:
        - registry: example.com
          password: hunter3
        - registry: example.org
          password:
            from_secret: org_password
`,
			want: map[string]string{
				"steps.build.settings.password":           "`password` takes a secret. Pass it with `from_secret:` instead of writing the value into the pipeline.",
				"steps.build.settings.logins[0].password": "`logins[0].password` takes a secret. Pass it with `from_secret:` instead of writing the value into the pipeline.",
			},
		},
		{
			name: "deprecated setting",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      repo: example/app
      auto_tag: true
`,
			want: map[string]string{
				"steps.build.settings.auto_tag": "The setting `auto_tag` of the `docker-buildx` plugin is deprecated. Use `tags` instead.",
			},
		},
		{
			name: "plugin without manifest",
			yaml: `
steps:
  build:
    image: example/unknown
    settings:
      anything: 1
`,
			want: map[string]string{},
		},
		{
			name: "plugin that allows additional settings",
			yaml: `
steps:
  build:
    image: example/passthrough
    settings:
      anything: 1
`,
			want: map[string]string{},
		},
		{
			name: "undeclared output",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      repo: example/app
  deploy:
    image: alpine
    environment:
      DIGEST:
        from_step: build.digest
      SIZE:
        from_step: build.size
    commands: [echo $DIGEST]
`,
			want: map[string]string{
				"steps.deploy.environment": "`from_step: build.size` names an output the `docker-buildx` plugin does not declare. Double-check for typos.",
			},
		},
		{
			name: "plugin step without settings",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
  deploy:
    image: alpine
    environment:
      SIZE:
        from_step: build.size
    commands: [echo $SIZE]
`,
			want: map[string]string{
				"steps.build.settings":     "The `docker-buildx` plugin requires the setting `repo`.",
				"steps.deploy.environment": "`from_step: build.size` names an output the `docker-buildx` plugin does not declare. Double-check for typos.",
			},
		},
		{
			name: "required setting without a value",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      repo:
`,
			want: map[string]string{
				"steps.build.settings":      "The `docker-buildx` plugin requires the setting `repo`.",
				"steps.build.settings.repo": "Expected boolean or number or string or array or object, got null.",
			},
		},
		{
			name: "secret list and secret object",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      repo: example/app
      tokens: [abc, {from_secret: token}]
      creds:
        user: alice
        pass:
          from_secret:
            name: vault-pass
`,
			want: map[string]string{
				"steps.build.settings.tokens[0]":  "`tokens[0]` takes a secret. Pass it with `from_secret:` instead of writing the value into the pipeline.",
				"steps.build.settings.creds.user": "`creds.user` takes a secret. Pass it with `from_secret:` instead of writing the value into the pipeline.",
			},
		},
		{
			name: "deprecated alias",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      repo: example/app
      tag-list: latest
`,
			want: map[string]string{
				"steps.build.settings.tag-list": "`tag-list` is a deprecated name of the setting `tags` of the `docker-buildx` plugin. Use `tags` instead.",
			},
		},
		{
			name: "setting and alias both set",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      repo: example/app
      tag: latest
      tags: [latest, v1]
`,
			want: map[string]string{
				"steps.build.settings": "`tag`, `tags` are names of the same setting `tags` of the `docker-buildx` plugin. Keep one of them.",
			},
		},
		{
			name: "same setting in two spellings",
			yaml: `
steps:
  build:
    image: example/unknown
    settings:
      repo: a
      REPO: b
`,
			want: map[string]string{
				"steps.build.settings": "`REPO`, `repo` all set the variable `PLUGIN_REPO`, so the plugin gets only one of them. Keep one spelling.",
			},
		},
		{
			name: "no suggestion for a short key",
			yaml: `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      repo: example/app
      bx: 1
`,
			want: map[string]string{
				"steps.build.settings.bx": "`bx` is not a setting of the `docker-buildx` plugin.",
			},
		},
		{
			name: "services are not checked",
			yaml: `
services:
  registry:
    image: codefloe.com/crow-plugins/docker-buildx
steps:
  build:
    image: alpine
    commands: [echo ok]
`,
			want: map[string]string{},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, manifestFindings(lintWithIndex(t, c.yaml)))
		})
	}
}

func TestLintPluginManifestWithoutResolver(t *testing.T) {
	src := `
steps:
  build:
    image: codefloe.com/crow-plugins/docker-buildx
    settings:
      platfrms: linux/arm64
`
	conf, err := yaml.ParseString(src)
	require.NoError(t, err)
	lintErr := linter.New().Lint([]*linter.WorkflowConfig{{File: "test.yaml", RawConfig: src, Workflow: conf}})
	assert.Empty(t, manifestFindings(errors.GetPipelineErrors(lintErr)))
}
