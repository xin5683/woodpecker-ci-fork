// Copyright 2026 Crow Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package types

import "context"

const (
	// StepOutputEnv is the environment variable that holds the path of the
	// file a step writes its outputs to.
	StepOutputEnv = "CI_STEP_OUTPUT"
	// MaxStepOutputSize is the largest output file of a step the agent
	// accepts. It matches the size Kubernetes keeps of a termination message.
	MaxStepOutputSize = 4096
)

// StepOutputCollector is an optional interface for backends that can hand the
// outputs a step wrote to $CI_STEP_OUTPUT back to the agent.
type StepOutputCollector interface {
	// StepOutputPath returns the path, as seen by the step, that
	// $CI_STEP_OUTPUT is set to. For a step without CollectOutputs it is a
	// path that discards what is written to it. It is empty when the backend
	// cannot collect the outputs of this step.
	StepOutputPath(step *Step, taskUUID string) string

	// ReadStepOutput returns what a step with CollectOutputs wrote to
	// $CI_STEP_OUTPUT. It is called after the step exited and before it is
	// destroyed, and returns nothing when the step did not write the file.
	ReadStepOutput(ctx context.Context, step *Step, taskUUID string) ([]byte, error)
}
