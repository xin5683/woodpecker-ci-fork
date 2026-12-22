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

package linter

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/compiler/settings"
	"codefloe.com/crowci/crow/v7/pipeline/frontend/yaml/types"
	"codefloe.com/crowci/crow/v7/shared/pluginregistry"
)

// fromSecretKey is the key that takes a setting's value from a secret.
const fromSecretKey = "from_secret"

// maxSuggestionDistance is the largest edit distance at which an unknown
// setting gets a "did you mean" suggestion.
const maxSuggestionDistance = 2

// suggestionCharsPerEdit is how many characters a key needs per allowed edit,
// so that a two-letter key gets no suggestion at all.
const suggestionCharsPerEdit = 3

// ManifestResolver finds the manifest of a plugin image. It returns nil when
// it knows no manifest for the image.
type ManifestResolver interface {
	Manifest(image string) *pluginregistry.Manifest
}

// pluginManifest returns the manifest of a plugin step, or nil when the step
// is not a plugin or its manifest is unknown. A step is a plugin when it has
// `settings:` or runs its image without commands, so a plugin step that only
// relies on defaults is checked too.
func (l *Linter) pluginManifest(c *types.Container) *pluginregistry.Manifest {
	if l.manifests == nil || c == nil {
		return nil
	}
	if len(c.Settings) == 0 && !c.IsPlugin() {
		return nil
	}
	return l.manifests.Manifest(c.Image)
}

// lintDuplicateSettings warns about settings that a step sets twice under
// different spellings, such as `repo` and `REPO`: both become the same
// variable, and which value the plugin gets is undefined.
func (l *Linter) lintDuplicateSettings(config *WorkflowConfig, c *types.Container, area string) error {
	byKey := map[string][]string{}
	for _, key := range sortedKeys(c.Settings) {
		norm := pluginregistry.NormalizeKey(key)
		byKey[norm] = append(byKey[norm], key)
	}
	var linterErr error
	for _, norm := range sortedKeys(byKey) {
		if keys := byKey[norm]; len(keys) > 1 {
			linterErr = errors.Join(linterErr, newLinterError(
				fmt.Sprintf("%s all set the variable `PLUGIN_%s`, so the plugin gets only one of them. Keep one spelling.", quoteList(keys), norm),
				config.File, fmt.Sprintf("%s.%s.settings", area, c.Name), true,
			))
		}
	}
	return linterErr
}

// lintPluginManifest checks a plugin step's `settings:` against the plugin's
// manifest. All findings are warnings: a manifest can lag behind the plugin
// version a step uses.
func (l *Linter) lintPluginManifest(config *WorkflowConfig, c *types.Container, area string) error {
	if area == "services" {
		return nil
	}
	m := l.pluginManifest(c)
	if m == nil {
		return nil
	}

	var linterErr error
	field := fmt.Sprintf("%s.%s.settings", area, c.Name)
	warn := func(msg, field string) {
		linterErr = errors.Join(linterErr, newLinterError(msg, config.File, field, true))
	}

	// keys holds the keys of the step that set each declared setting, by the
	// setting's name; a nil value does not reach the plugin and does not count.
	keys := map[string][]string{}
	for _, key := range sortedKeys(c.Settings) {
		keyField := field + "." + key
		ref, ok := m.LookupSetting(key)
		if !ok {
			if !m.AdditionalSettings {
				msg := fmt.Sprintf("`%s` is not a setting of the `%s` plugin.", key, m.Name)
				if suggestion := suggestSetting(m, key); suggestion != "" {
					msg += fmt.Sprintf(" Did you mean `%s`?", suggestion)
				}
				warn(msg, keyField)
			}
			continue
		}
		if c.Settings[key] != nil {
			keys[ref.Name] = append(keys[ref.Name], key)
		}
		switch {
		case ref.Setting.Deprecated != "":
			warn(fmt.Sprintf("The setting `%s` of the `%s` plugin is deprecated. %s", key, m.Name, ref.Setting.Deprecated), keyField)
		case ref.Alias != nil && ref.Alias.Deprecated != "":
			warn(fmt.Sprintf("`%s` is a deprecated name of the setting `%s` of the `%s` plugin. %s", key, ref.Name, m.Name, ref.Alias.Deprecated), keyField)
		}
		for _, path := range secretLiterals(ref.Setting, c.Settings[key], keyField, false) {
			warn(fmt.Sprintf("`%s` takes a secret. Pass it with `%s:` instead of writing the value into the pipeline.", strings.TrimPrefix(path, field+"."), fromSecretKey), path)
		}
	}

	for _, name := range m.SettingNames() {
		s := m.Settings[name]
		set := keys[name]
		switch {
		case len(set) == 0 && s.Required && s.Default == nil:
			warn(fmt.Sprintf("The `%s` plugin requires the setting `%s`.", m.Name, name), field)
		case len(set) > 1 && distinctVariables(set):
			warn(fmt.Sprintf("%s are names of the same setting `%s` of the `%s` plugin. Keep one of them.", quoteList(set), name, m.Name), field)
		}
	}

	return linterErr
}

// distinctVariables reports whether keys become more than one variable;
// spellings of the same variable are reported by lintDuplicateSettings.
func distinctVariables(keys []string) bool {
	first := pluginregistry.NormalizeKey(keys[0])
	for _, k := range keys[1:] {
		if pluginregistry.NormalizeKey(k) != first {
			return true
		}
	}
	return false
}

func quoteList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "`" + item + "`"
	}
	return strings.Join(quoted, ", ")
}

// secretLiterals returns the paths below field that hold a literal value for
// a secret setting. A setting marked secret makes everything below it secret.
// A value taken with `from_secret:` or `from_step:` is fine.
func secretLiterals(s *pluginregistry.Setting, value any, field string, secret bool) []string {
	secret = secret || (s != nil && s.Secret)
	if value == nil || (s == nil && !secret) {
		return nil
	}
	switch v := value.(type) {
	case map[string]any:
		if _, ok := v[fromSecretKey]; ok {
			return nil
		}
		if _, ok := v[settings.FromStepKey]; ok {
			return nil
		}
		var paths []string
		for _, key := range sortedKeys(v) {
			var sub *pluginregistry.Setting
			if s != nil {
				sub = s.Properties[key]
			}
			paths = append(paths, secretLiterals(sub, v[key], field+"."+key, secret)...)
		}
		return paths
	case []any:
		var elem *pluginregistry.Setting
		if s != nil {
			elem = s.Items
		}
		var paths []string
		for i, item := range v {
			paths = append(paths, secretLiterals(elem, item, fmt.Sprintf("%s[%d]", field, i), secret)...)
		}
		return paths
	case string:
		if secret && v != "" {
			return []string{field}
		}
	default:
		if secret {
			return []string{field}
		}
	}
	return nil
}

// undeclaredOutput reports whether producer is a plugin step whose manifest
// lists its outputs without key.
func (l *Linter) undeclaredOutput(producer *types.Container, key string) (*pluginregistry.Manifest, bool) {
	m := l.pluginManifest(producer)
	if m == nil || m.Outputs == nil {
		return nil, false
	}
	_, ok := m.Outputs[key]
	return m, !ok
}

// suggestSetting returns the declared setting closest to an unknown key, or
// "" when none is close. Short keys need a closer match, so that `by` does not
// suggest `to`.
func suggestSetting(m *pluginregistry.Manifest, key string) string {
	want := pluginregistry.NormalizeKey(key)
	limit := min(maxSuggestionDistance, len([]rune(want))/suggestionCharsPerEdit)
	best, bestDistance := "", limit+1
	for _, name := range m.SettingNames() {
		candidates := []string{name}
		for _, a := range m.Settings[name].Aliases {
			candidates = append(candidates, a.Name)
		}
		for _, candidate := range candidates {
			if d := editDistance(want, pluginregistry.NormalizeKey(candidate)); d < bestDistance {
				best, bestDistance = name, d
			}
		}
	}
	return best
}

// editDistance returns the Levenshtein distance between a and b.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
