// Copyright 2025 Crow CI Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package base

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/shared/yaml"
)

type structDependsOn struct {
	Foo DependsOn `yaml:"foo,omitempty"`
}

func TestDependsOnUnmarshal(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		yaml string
		want DependsOn
	}{
		{name: "absent", yaml: `{}`, want: nil},
		{name: "null", yaml: `{foo: null}`, want: nil},
		{name: "empty string", yaml: `{foo: ""}`, want: nil},
		{name: "empty list stays distinct from absent", yaml: `{foo: []}`, want: DependsOn{}},
		{name: "string", yaml: `{foo: bar}`, want: DependsOn{{Name: "bar"}}},
		{name: "string list", yaml: `{foo: [bar, baz]}`, want: DependsOn{{Name: "bar"}, {Name: "baz"}}},
		{
			name: "mixed list",
			yaml: `{foo: [bar, {name: baz, optional: true}]}`,
			want: DependsOn{{Name: "bar"}, {Name: "baz", Optional: true}},
		},
		{name: "object without optional", yaml: `{foo: [{name: bar}]}`, want: DependsOn{{Name: "bar"}}},
		{name: "optional false", yaml: `{foo: [{name: bar, optional: false}]}`, want: DependsOn{{Name: "bar"}}},
		{name: "name with a colon", yaml: `{foo: [build: linux]}`, want: DependsOn{{Name: "build: linux"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got structDependsOn
			require.NoError(t, yaml.Unmarshal([]byte(tc.yaml), &got))
			assert.Equal(t, tc.want, got.Foo)
		})
	}
}

func TestDependsOnUnmarshalRejectsInvalidObjects(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		yaml string
		want string
	}{
		{name: "number entry", yaml: `{foo: [1]}`, want: "cannot unmarshal"},
		{name: "scalar number", yaml: `{foo: 1}`, want: "failed to unmarshal"},
		{name: "optional is no boolean", yaml: `{foo: [{name: bar, optional: "yes"}]}`, want: "must be a boolean"},
		{name: "name is no string", yaml: `{foo: [{name: 1, optional: true}]}`, want: "must be a string"},
		{name: "empty name", yaml: `{foo: [{name: "", optional: true}]}`, want: "must not be empty"},
		{name: "optional without a name", yaml: `{foo: [{optional: true}]}`, want: "requires a `name`"},
		{name: "unknown key", yaml: `{foo: [{name: bar, required: true}]}`, want: "unknown key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got structDependsOn
			assert.ErrorContains(t, yaml.Unmarshal([]byte(tc.yaml), &got), tc.want)
		})
	}
}

func TestDependsOnNames(t *testing.T) {
	t.Parallel()

	deps := DependsOn{{Name: "a"}, {Name: "b", Optional: true}, {Name: "c"}}
	assert.Equal(t, []string{"a", "b", "c"}, deps.Names())
	assert.Equal(t, []string{"a", "c"}, deps.RequiredNames())
	assert.Equal(t, []string{"b"}, deps.OptionalNames())

	// nil and empty differ for steps: an empty list asks for DAG mode.
	assert.Nil(t, DependsOn(nil).Names())
	assert.NotNil(t, DependsOn{}.Names())
	assert.Empty(t, DependsOn{}.Names())
}

func TestNewDependsOn(t *testing.T) {
	t.Parallel()

	assert.Nil(t, NewDependsOn())
	assert.Equal(t, DependsOn{}, NewDependsOn([]string{}...))
	assert.Equal(t, DependsOn{{Name: "a"}, {Name: "b"}}, NewDependsOn("a", "b"))
}
