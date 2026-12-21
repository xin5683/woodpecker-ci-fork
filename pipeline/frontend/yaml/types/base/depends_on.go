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
	"errors"
	"fmt"
)

const (
	dependencyNameKey     = "name"
	dependencyOptionalKey = "optional"
)

// Dependency is a single entry of `depends_on`.
type Dependency struct {
	Name string `yaml:"name"`
	// Optional drops the dependency if the step or workflow it names is not part
	// of the pipeline, instead of treating that as a missing dependency.
	Optional bool `yaml:"optional,omitempty"`
}

// DependsOn is the `depends_on` list of a step or workflow. Like StringOrSlice
// it accepts a string or a list of strings, and list entries can also be
// objects with a `name` and an `optional` flag.
//
// A nil list is not the same as an empty one: `depends_on: []` on a step asks
// for DAG mode.
type DependsOn []Dependency

// NewDependsOn returns a list of required dependencies.
func NewDependsOn(names ...string) DependsOn {
	if names == nil {
		return nil
	}
	deps := make(DependsOn, 0, len(names))
	for _, name := range names {
		deps = append(deps, Dependency{Name: name})
	}
	return deps
}

// UnmarshalYAML implements the Unmarshaler interface.
func (d *DependsOn) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}

	switch value := raw.(type) {
	case nil:
		*d = nil
	case string:
		if value == "" {
			*d = nil
			return nil
		}
		*d = NewDependsOn(value)
	case []any:
		deps := make(DependsOn, 0, len(value))
		for _, entry := range value {
			dep, err := parseDependency(entry)
			if err != nil {
				return err
			}
			deps = append(deps, dep)
		}
		*d = deps
	default:
		return errors.New("failed to unmarshal DependsOn")
	}
	return nil
}

func parseDependency(entry any) (Dependency, error) {
	switch value := entry.(type) {
	case string:
		return Dependency{Name: value}, nil
	case map[string]any:
		_, hasName := value[dependencyNameKey]
		_, hasOptional := value[dependencyOptionalKey]
		if hasName || hasOptional {
			return dependencyFromObject(value)
		}
		// A name holding a colon that YAML parsed as a map, see toStrings.
		return Dependency{Name: mapToString(value)}, nil
	default:
		return Dependency{}, fmt.Errorf("cannot unmarshal '%v' of type %T into a dependency", entry, entry)
	}
}

func dependencyFromObject(object map[string]any) (Dependency, error) {
	var dep Dependency
	for key, value := range object {
		switch key {
		case dependencyNameKey:
			name, ok := value.(string)
			if !ok {
				return dep, fmt.Errorf("dependency `name` must be a string, got %T", value)
			}
			dep.Name = name
		case dependencyOptionalKey:
			optional, ok := value.(bool)
			if !ok {
				return dep, fmt.Errorf("dependency `optional` must be a boolean, got %T", value)
			}
			dep.Optional = optional
		default:
			return dep, fmt.Errorf("unknown key `%s` in dependency", key)
		}
	}
	if _, ok := object[dependencyNameKey]; !ok {
		return dep, errors.New("dependency requires a `name`")
	}
	if dep.Name == "" {
		return dep, errors.New("dependency `name` must not be empty")
	}
	return dep, nil
}

// Names returns the names of all dependencies, keeping a nil list apart from an
// empty one.
func (d DependsOn) Names() []string {
	return d.names(func(Dependency) bool { return true })
}

// RequiredNames returns the names of the dependencies that are not optional.
func (d DependsOn) RequiredNames() []string {
	return d.names(func(dep Dependency) bool { return !dep.Optional })
}

// OptionalNames returns the names of the optional dependencies.
func (d DependsOn) OptionalNames() []string {
	return d.names(func(dep Dependency) bool { return dep.Optional })
}

func (d DependsOn) names(keep func(Dependency) bool) []string {
	if d == nil {
		return nil
	}
	names := make([]string, 0, len(d))
	for _, dep := range d {
		if keep(dep) {
			names = append(names, dep.Name)
		}
	}
	return names
}
