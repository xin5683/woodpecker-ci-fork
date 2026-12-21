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

package settings

import (
	"fmt"
	"regexp"
	"strings"

	backend_types "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// FromStepKey is the key of a setting or environment value that takes its
// value from an output of another step, as in `from_step: version.tag`.
const FromStepKey = "from_step"

var stepOutputKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// ParseStepOutputRef parses a `step.key` reference to a step output. The key
// follows the last dot, so step names may contain dots.
func ParseStepOutputRef(s string) (backend_types.StepOutputRef, error) {
	step, key, ok := cutLast(s, ".")
	if !ok || step == "" || key == "" {
		return backend_types.StepOutputRef{}, fmt.Errorf("`%s: %s` must have the form `<step>.<key>`", FromStepKey, s)
	}
	if !stepOutputKeyPattern.MatchString(key) {
		return backend_types.StepOutputRef{}, fmt.Errorf("`%s: %s`: %q is not a valid output key, use letters, digits, `_` and `-`", FromStepKey, s, key)
	}
	return backend_types.StepOutputRef{Step: step, Key: key}, nil
}

func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

// StepOutputRefs returns the step output references of the settings or
// environment values in from, keyed by the environment variable they set
// (named like ParamsToEnv names them), and a copy of from without them.
//
// A reference has to be the whole value: its value is only known when the
// step starts, long after the other values were encoded.
func StepOutputRefs(from map[string]any, prefix string, upper bool) (map[string]any, map[string]backend_types.StepOutputRef, error) {
	var refs map[string]backend_types.StepOutputRef
	rest := make(map[string]any, len(from))
	for k, v := range from {
		m, isMap := v.(map[string]any)
		refI, isRef := m[FromStepKey]
		if !isMap || !isRef {
			if hasStepOutputRef(v) {
				return nil, nil, fmt.Errorf("`%s` of %q must be the whole value, it cannot be nested in a list or map", FromStepKey, k)
			}
			rest[k] = v
			continue
		}
		if len(m) != 1 {
			return nil, nil, fmt.Errorf("%q cannot have other keys next to `%s`", k, FromStepKey)
		}
		refStr, ok := refI.(string)
		if !ok {
			return nil, nil, fmt.Errorf("`%s` of %q must be a string of the form `<step>.<key>`", FromStepKey, k)
		}
		ref, err := ParseStepOutputRef(refStr)
		if err != nil {
			return nil, nil, fmt.Errorf("%q: %w", k, err)
		}
		env := sanitizeParamKey(prefix, upper, k)
		if isReservedEnv(env) {
			return nil, nil, fmt.Errorf("%q cannot take its value from `%s`, the agent and backends read it themselves", k, FromStepKey)
		}
		if refs == nil {
			refs = map[string]backend_types.StepOutputRef{}
		}
		refs[env] = ref
	}
	return rest, refs, nil
}

// isReservedEnv reports whether an environment variable is one the agent or
// the backends set or read, which output values of other steps must not
// change: they decide container names, scheduling, the clone credentials and
// where the step writes its own outputs.
func isReservedEnv(name string) bool {
	upper := strings.ToUpper(name)
	return strings.HasPrefix(upper, "CI_") ||
		strings.HasPrefix(upper, "DRONE_") ||
		upper == "HOME" ||
		upper == "USERPROFILE"
}

// hasStepOutputRef reports whether v contains a step output reference.
func hasStepOutputRef(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		if _, ok := v[FromStepKey]; ok {
			return true
		}
		for _, val := range v {
			if hasStepOutputRef(val) {
				return true
			}
		}
	case []any:
		for _, val := range v {
			if hasStepOutputRef(val) {
				return true
			}
		}
	}
	return false
}
