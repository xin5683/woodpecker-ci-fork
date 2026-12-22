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

package compiler

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/metadata"
	yaml_types "codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/types"
)

const (
	testCloneImage = "codefloe.com/crow-plugins/clone:1.0.0"
	testNetrcUser  = "octocat"
)

// compileCloneAndStep compiles a workflow whose clone section and steps both
// hold the given container, and returns the two compiled steps.
func compileCloneAndStep(t *testing.T, container yaml_types.Container, opts ...Option) (cloneStep, workStep *backend_types.Step, err error) {
	t.Helper()

	opts = append([]Option{
		WithNetrc(testNetrcUser, "password", "forge.example.com"),
		WithPrefix("test"),
		WithMetadata(metadata.Metadata{Curr: metadata.Pipeline{Event: metadata.EventPush}}),
	}, opts...)

	clone, work := container, container
	clone.Name, work.Name = "clone", "fetch"
	conf, err := New(opts...).Compile(&yaml_types.Workflow{
		Clone: yaml_types.ContainerList{ContainerList: []*yaml_types.Container{&clone}},
		Steps: yaml_types.ContainerList{ContainerList: []*yaml_types.Container{&work}},
	})
	if err != nil {
		return nil, nil, err
	}

	for _, stage := range conf.Stages {
		for _, step := range stage.Steps {
			switch step.Name {
			case "clone":
				cloneStep = step
			case "fetch":
				workStep = step
			}
		}
	}
	require.NotNil(t, cloneStep)
	require.NotNil(t, workStep)
	return cloneStep, workStep, nil
}

func TestCloneCredentialsKeepPluginHome(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		container yaml_types.Container
		opts      []Option
		wantNetrc bool
		wantHome  string
		wantSet   bool
	}{
		{
			name:      "trusted clone plugin drops the home setting",
			container: yaml_types.Container{Image: testCloneImage, Settings: map[string]any{"home": "/crow/src", "depth": 1}},
			wantNetrc: true,
		},
		{
			name:      "trusted clone plugin drops every spelling of the home setting",
			container: yaml_types.Container{Image: testCloneImage, Settings: map[string]any{"HoMe": "/crow/src"}},
			wantNetrc: true,
		},
		{
			name:      "trusted clone plugin keeps the home of the server environment",
			container: yaml_types.Container{Image: testCloneImage, Settings: map[string]any{"home": "/crow/src"}},
			opts:      []Option{WithEnviron(map[string]string{"PLUGIN_HOME": "/srv/home"})},
			wantNetrc: true,
			wantHome:  "/srv/home",
			wantSet:   true,
		},
		{
			name:      "repository with the security privilege keeps the home setting",
			container: yaml_types.Container{Image: testCloneImage, Settings: map[string]any{"home": "/crow/src"}},
			opts:      []Option{WithTrustedSecurity(true)},
			wantNetrc: true,
			wantHome:  "/crow/src",
			wantSet:   true,
		},
		{
			name:      "other plugin gets no credentials and keeps its settings",
			container: yaml_types.Container{Image: "example.com/some/plugin:1", Settings: map[string]any{"home": "/crow/src"}},
			wantHome:  "/crow/src",
			wantSet:   true,
		},
		{
			name:      "clone image with environment is no plugin and gets no credentials",
			container: yaml_types.Container{Image: testCloneImage, Environment: map[string]any{"HOME": "/crow/src"}},
		},
		{
			name:      "clone image with commands is no plugin and gets no credentials",
			container: yaml_types.Container{Image: testCloneImage, Commands: []string{"env"}},
		},
		{
			name:      "clone image with an entrypoint is no plugin and gets no credentials",
			container: yaml_types.Container{Image: testCloneImage, Entrypoint: []string{"/bin/sh", "-c", "env"}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cloneStep, workStep, err := compileCloneAndStep(t, test.container, test.opts...)
			require.NoError(t, err)

			for _, step := range []*backend_types.Step{cloneStep, workStep} {
				if test.wantNetrc {
					assert.Equal(t, testNetrcUser, step.Environment["CI_NETRC_USERNAME"], step.Name)
					assert.Equal(t, "password", step.Environment["CI_NETRC_PASSWORD"], step.Name)
					assert.Equal(t, "forge.example.com", step.Environment["CI_NETRC_MACHINE"], step.Name)
				} else {
					assert.NotContains(t, step.Environment, "CI_NETRC_USERNAME", step.Name)
					assert.NotContains(t, step.Environment, "CI_NETRC_PASSWORD", step.Name)
					assert.NotContains(t, step.Environment, "CI_NETRC_MACHINE", step.Name)
				}

				home, isSet := step.Environment["PLUGIN_HOME"]
				assert.Equal(t, test.wantSet, isSet, step.Name)
				assert.Equal(t, test.wantHome, home, step.Name)
			}
		})
	}
}

func TestCloneCredentialsDropHomeFromSecretAndStepOutput(t *testing.T) {
	t.Parallel()

	secret := WithSecret(Secret{Name: "clone_home", Value: "/crow/src", Events: []string{"push"}})

	cloneStep, workStep, err := compileCloneAndStep(t, yaml_types.Container{
		Image:    testCloneImage,
		Settings: map[string]any{"home": map[string]any{"from_secret": "clone_home"}},
	}, secret)
	require.NoError(t, err)
	for _, step := range []*backend_types.Step{cloneStep, workStep} {
		assert.NotContains(t, step.Environment, "PLUGIN_HOME", step.Name)
		assert.NotContains(t, step.SecretMapping, "PLUGIN_HOME", step.Name)
		assert.Equal(t, testNetrcUser, step.Environment["CI_NETRC_USERNAME"], step.Name)
	}

	// With the security privilege the secret reaches the plugin as before.
	cloneStep, _, err = compileCloneAndStep(t, yaml_types.Container{
		Image:    testCloneImage,
		Settings: map[string]any{"home": map[string]any{"from_secret": "clone_home"}},
	}, secret, WithTrustedSecurity(true))
	require.NoError(t, err)
	assert.Equal(t, "/crow/src", cloneStep.Environment["PLUGIN_HOME"])
	assert.Contains(t, cloneStep.SecretMapping, "PLUGIN_HOME")

	conf, err := New(WithNetrc(testNetrcUser, "password", "forge.example.com"), WithPrefix("test")).Compile(&yaml_types.Workflow{
		SkipClone: true,
		Steps: yaml_types.ContainerList{ContainerList: []*yaml_types.Container{
			{Name: "prepare", Image: "alpine", Commands: []string{"echo dir=/crow/src >> $CROW_OUTPUT"}},
			{
				Name:     "fetch",
				Image:    testCloneImage,
				Settings: map[string]any{"home": map[string]any{"from_step": "prepare.dir"}},
			},
		}},
	})
	require.NoError(t, err)
	var fetch *backend_types.Step
	for _, stage := range conf.Stages {
		for _, step := range stage.Steps {
			if step.Name == "fetch" {
				fetch = step
			}
		}
	}
	require.NotNil(t, fetch)
	assert.NotContains(t, fetch.OutputRefs, "PLUGIN_HOME")
	assert.NotContains(t, fetch.Environment, "PLUGIN_HOME")
	assert.Equal(t, testNetrcUser, fetch.Environment["CI_NETRC_USERNAME"])
}

func TestCloneCredentialsRefuseVolumes(t *testing.T) {
	t.Parallel()

	volume := func(source, destination string) yaml_types.Volumes {
		return yaml_types.Volumes{Volumes: []*yaml_types.Volume{{Source: source, Destination: destination}}}
	}

	tests := []struct {
		name      string
		container yaml_types.Container
		opts      []Option
		wantErr   bool
	}{
		{
			name:      "trusted clone plugin with a temp volume",
			container: yaml_types.Container{Image: testCloneImage, TempVolumes: volume("home", "/app")},
			wantErr:   true,
		},
		{
			name:      "trusted clone plugin with a volume",
			container: yaml_types.Container{Image: testCloneImage, Volumes: volume("/srv/data", "/app")},
			wantErr:   true,
		},
		{
			name:      "repository with the security privilege",
			container: yaml_types.Container{Image: testCloneImage, TempVolumes: volume("home", "/app")},
			opts:      []Option{WithTrustedSecurity(true)},
		},
		{
			name:      "other plugin with a temp volume",
			container: yaml_types.Container{Image: "example.com/some/plugin:1", TempVolumes: volume("home", "/app")},
		},
		{
			name:      "clone image with commands and a temp volume",
			container: yaml_types.Container{Image: testCloneImage, Commands: []string{"env"}, TempVolumes: volume("home", "/app")},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, _, err := compileCloneAndStep(t, test.container, test.opts...)
			if test.wantErr {
				require.ErrorContains(t, err, ErrCloneCredentialsVolumes.Error())
				return
			}
			require.NoError(t, err)
		})
	}
}
