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

// Package pluginregistry holds plugin manifests, the `plugin.yaml` a plugin
// ships to declare its settings and outputs, and the plugin registry index
// that collects them.
package pluginregistry

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	goyaml "github.com/goccy/go-yaml"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// ManifestVersion is the only manifest format version this build understands.
const ManifestVersion = 1

//go:embed plugin.schema.json
var manifestSchema []byte

// ManifestSchema returns the JSON schema of `plugin.yaml`.
func ManifestSchema() []byte {
	return slices.Clone(manifestSchema)
}

// Manifest describes a plugin: what it does and which settings and outputs it
// has. Crow never grants a plugin anything because its manifest asks for it,
// so fields such as Privileged are informational.
type Manifest struct {
	Version     int      `json:"version"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Icon        string   `json:"icon,omitempty"`
	Source      string   `json:"source,omitempty"`
	Image       string   `json:"image,omitempty"`
	License     string   `json:"license,omitempty"`
	Categories  []string `json:"categories,omitempty"`
	Platforms   []string `json:"platforms,omitempty"`
	Privileged  bool     `json:"privileged,omitempty"`
	// AdditionalSettings allows settings that are not declared in Settings,
	// for plugins that pass arbitrary keys through.
	AdditionalSettings bool                `json:"additional_settings,omitempty"`
	Settings           map[string]*Setting `json:"settings,omitempty"`
	// Outputs are the keys the plugin writes to `$CI_STEP_OUTPUT`. Nil means
	// the manifest does not say; an empty map means the plugin writes none.
	Outputs map[string]*Output `json:"outputs,omitempty"`
}

// Setting describes one plugin setting. Its fields are a subset of JSON
// Schema plus Required, Secret, Deprecated and Aliases.
type Setting struct {
	Type        Types               `json:"type,omitempty"`
	Description string              `json:"description,omitempty"`
	Required    bool                `json:"required,omitempty"`
	Secret      bool                `json:"secret,omitempty"`
	Default     any                 `json:"default,omitempty"`
	Enum        []any               `json:"enum,omitempty"`
	Examples    []any               `json:"examples,omitempty"`
	Aliases     []Alias             `json:"aliases,omitempty"`
	Deprecated  string              `json:"deprecated,omitempty"`
	Items       *Setting            `json:"items,omitempty"`
	Properties  map[string]*Setting `json:"properties,omitempty"`
}

// Alias is another name a plugin reads a setting under. In a manifest it is
// either a plain name or an object with a name and a deprecation message.
type Alias struct {
	Name string `json:"name"`
	// Deprecated says what to use instead when the alias is an old name.
	Deprecated string `json:"deprecated,omitempty"`
}

// UnmarshalJSON accepts a plain name as well as an object.
func (a *Alias) UnmarshalJSON(data []byte) error {
	var name string
	if err := json.Unmarshal(data, &name); err == nil {
		*a = Alias{Name: name}
		return nil
	}
	type plain Alias
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*a = Alias(p)
	return nil
}

// MarshalJSON writes an alias without a deprecation message as a plain name.
func (a Alias) MarshalJSON() ([]byte, error) {
	if a.Deprecated == "" {
		return json.Marshal(a.Name)
	}
	type plain Alias
	return json.Marshal(plain(a))
}

// Output describes one key a plugin writes to `$CI_STEP_OUTPUT`.
type Output struct {
	Description string `json:"description,omitempty"`
}

// Types is a setting's JSON Schema type: one name or a list of names.
type Types []string

// UnmarshalJSON accepts a single type name as well as a list.
func (t *Types) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*t = Types{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return err
	}
	*t = many
	return nil
}

// MarshalJSON writes a single type as a plain string.
func (t Types) MarshalJSON() ([]byte, error) {
	if len(t) == 1 {
		return json.Marshal(t[0])
	}
	return json.Marshal([]string(t))
}

// NormalizeKey returns the form of a setting name that decides which
// environment variable it becomes: `skip-tags`, `skip.tags` and `skip_tags`
// all end up as `PLUGIN_SKIP_TAGS`, so they are the same setting.
func NormalizeKey(name string) string {
	return strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(name))
}

// SettingRef is a declared setting found by its name or an alias.
type SettingRef struct {
	// Name is the name the manifest declares the setting under.
	Name    string
	Setting *Setting
	// Alias is the alias that matched, or nil when the declared name did.
	Alias *Alias
}

// LookupSetting finds a setting by any spelling of its name or an alias.
func (m *Manifest) LookupSetting(name string) (SettingRef, bool) {
	return lookupSetting(m.Settings, name)
}

func lookupSetting(settings map[string]*Setting, name string) (SettingRef, bool) {
	want := NormalizeKey(name)
	for declared, s := range settings {
		if NormalizeKey(declared) == want {
			return SettingRef{Name: declared, Setting: s}, true
		}
		for i := range s.Aliases {
			if NormalizeKey(s.Aliases[i].Name) == want {
				return SettingRef{Name: declared, Setting: s, Alias: &s.Aliases[i]}, true
			}
		}
	}
	return SettingRef{}, false
}

// SettingNames returns the declared setting names, sorted.
func (m *Manifest) SettingNames() []string {
	names := make([]string, 0, len(m.Settings))
	for name := range m.Settings {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

var compiledManifestSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(manifestSchema))
	if err != nil {
		return nil, fmt.Errorf("parse plugin manifest schema: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("plugin.schema.json", doc); err != nil {
		return nil, fmt.Errorf("add plugin manifest schema: %w", err)
	}
	return compiler.Compile("plugin.schema.json")
})

// ParseManifest reads a `plugin.yaml` (or its JSON form) and validates it
// strictly against the manifest schema, for plugin authors and the registry.
// Crow reads manifests from an index with the lenient ParseIndex instead, so
// a manifest that uses a field added in a later Crow release still works.
func ParseManifest(data []byte) (*Manifest, error) {
	jsonData, err := goyaml.YAMLToJSON(data)
	if err != nil {
		return nil, fmt.Errorf("parse plugin manifest: %w", err)
	}
	return parseManifestStrict(jsonData)
}

// parseManifestLenient decodes a manifest, ignoring fields this Crow does not
// know, and only runs the checks the linter depends on.
func parseManifestLenient(data []byte) (*Manifest, error) {
	m := new(Manifest)
	if err := json.Unmarshal(data, m); err != nil {
		return nil, fmt.Errorf("parse plugin manifest: %w", err)
	}
	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("invalid plugin manifest: %w", err)
	}
	return m, nil
}

func parseManifestStrict(data []byte) (*Manifest, error) {
	sch, err := compiledManifestSchema()
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse plugin manifest: %w", err)
	}
	if err := sch.Validate(doc); err != nil {
		return nil, fmt.Errorf("invalid plugin manifest: %w", err)
	}
	m := new(Manifest)
	if err := json.Unmarshal(data, m); err != nil {
		return nil, fmt.Errorf("parse plugin manifest: %w", err)
	}
	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("invalid plugin manifest: %w", err)
	}
	return m, nil
}

// validate checks what the JSON schema cannot, and what the lenient parser
// needs: the format version, a name, and no two top-level setting names that
// become the same environment variable. Keys of nested objects reach the
// plugin as JSON, so they are not normalized and cannot collide.
func (m *Manifest) validate() error {
	if m.Version != ManifestVersion {
		return fmt.Errorf("unsupported manifest version %d, this Crow supports version %d", m.Version, ManifestVersion)
	}
	if m.Name == "" {
		return errors.New("the manifest has no name")
	}
	var errs error
	seen := map[string]string{}
	for _, declared := range sortedKeys(m.Settings) {
		s := m.Settings[declared]
		if s == nil {
			m.Settings[declared] = &Setting{}
			s = m.Settings[declared]
		}
		names := []string{declared}
		for _, a := range s.Aliases {
			names = append(names, a.Name)
		}
		for _, name := range names {
			key := NormalizeKey(name)
			if other, ok := seen[key]; ok {
				errs = errors.Join(errs, fmt.Errorf("settings: `%s` and `%s` name the same setting", other, name))
				continue
			}
			seen[key] = name
		}
	}
	return errs
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
