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

package pipeline

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"strings"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// stepOutputKeyPattern is the form of an output key, which keeps keys usable
// in the `step.key` references of pipeline files.
var stepOutputKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// ParseStepOutput parses the content of a $CI_STEP_OUTPUT file. Each line is
// either `key=value` or starts a multi-line value with `key<<DELIMITER`, which
// runs until a line that is exactly DELIMITER. Empty lines are ignored and a
// key that is set again keeps the last value.
func ParseStepOutput(data []byte) (map[string]string, error) {
	if len(data) > backend.MaxStepOutputSize {
		return nil, fmt.Errorf("$%s is %d bytes, larger than the %d bytes allowed", backend.StepOutputEnv, len(data), backend.MaxStepOutputSize)
	}

	outputs := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}

		key, value, isValue := strings.Cut(line, "=")
		heredocKey, delimiter, isHeredoc := strings.Cut(line, "<<")
		// The separator that comes first decides, so `a=b<<c` sets a to `b<<c`.
		if isHeredoc && (!isValue || len(heredocKey) < len(key)) {
			key = heredocKey
			if delimiter == "" {
				return nil, fmt.Errorf("$%s line %d: missing delimiter after `<<`", backend.StepOutputEnv, lineNo)
			}
			start := lineNo
			var lines []string
			closed := false
			for scanner.Scan() {
				lineNo++
				l := strings.TrimSuffix(scanner.Text(), "\r")
				if l == delimiter {
					closed = true
					break
				}
				lines = append(lines, l)
			}
			if !closed {
				return nil, fmt.Errorf("$%s line %d: value of %q is not closed by a line %q", backend.StepOutputEnv, start, key, delimiter)
			}
			value = strings.Join(lines, "\n")
		} else if !isValue {
			return nil, fmt.Errorf("$%s line %d: expected `key=value` or `key<<DELIMITER`", backend.StepOutputEnv, lineNo)
		}

		if !stepOutputKeyPattern.MatchString(key) {
			return nil, fmt.Errorf("$%s line %d: %q is not a valid output key, use letters, digits, `_` and `-`", backend.StepOutputEnv, lineNo, key)
		}
		outputs[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read $%s: %w", backend.StepOutputEnv, err)
	}
	return outputs, nil
}

// prepareStepOutputs points $CI_STEP_OUTPUT of a step at where the backend
// collects it from, and sets the environment variables that reference outputs
// of other steps. It runs before the step starts, when every step it depends
// on has finished.
func (r *Runtime) prepareStepOutputs(step *backend.Step) error {
	if step.Environment == nil {
		step.Environment = map[string]string{}
	}

	collector, ok := r.engine.(backend.StepOutputCollector)
	if ok {
		if path := collector.StepOutputPath(step, r.taskUUID); path != "" {
			step.Environment[backend.StepOutputEnv] = path
		} else if step.CollectOutputs {
			return fmt.Errorf("the %s backend cannot collect the outputs of step %q", r.engine.Name(), step.Name)
		}
	} else if step.CollectOutputs {
		return fmt.Errorf("the %s backend does not support step outputs, which step %q has to provide", r.engine.Name(), step.Name)
	}

	if len(step.OutputRefs) == 0 {
		return nil
	}

	r.outputsMu.RLock()
	defer r.outputsMu.RUnlock()
	for env, ref := range step.OutputRefs {
		outputs, ok := r.outputs[ref.Step]
		if !ok {
			return fmt.Errorf("output %q is not available: step %q did not run or did not succeed before this step", ref, ref.Step)
		}
		value, ok := outputs[ref.Key]
		if !ok {
			return fmt.Errorf("output %q is not available: step %q did not write %q to $%s", ref, ref.Step, ref.Key, backend.StepOutputEnv)
		}
		step.Environment[env] = value
	}
	return nil
}

// collectStepOutputs reads and records the outputs of a step that exited
// successfully, for the steps that reference them.
func (r *Runtime) collectStepOutputs(step *backend.Step, state *backend.State) error {
	if !step.CollectOutputs || state == nil || state.ExitCode != 0 || state.OOMKilled {
		return nil
	}
	collector, ok := r.engine.(backend.StepOutputCollector)
	if !ok {
		return nil
	}

	data, err := collector.ReadStepOutput(r.ctx, step, r.taskUUID)
	if err != nil {
		return fmt.Errorf("read $%s of step %q: %w", backend.StepOutputEnv, step.Name, err)
	}
	outputs, err := ParseStepOutput(data)
	if err != nil {
		return err
	}

	r.outputsMu.Lock()
	defer r.outputsMu.Unlock()
	if r.outputs == nil {
		r.outputs = map[string]map[string]string{}
	}
	r.outputs[step.Name] = outputs
	return nil
}
