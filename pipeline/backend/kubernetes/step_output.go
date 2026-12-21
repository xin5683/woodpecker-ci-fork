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

package kubernetes

import (
	"context"
	"fmt"

	meta_v1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"codefloe.com/crowci/crow/v7/pipeline/backend/common"
	"codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// stepOutputPath is the termination message file of a step container, which
// the kubelet creates writable for any user and reports, up to 4096 bytes, in
// the container status once the container terminated.
const stepOutputPath = "/dev/termination-log"

// StepOutputPath implements types.StepOutputCollector.
func (e *kube) StepOutputPath(step *types.Step, _ string) string {
	if !step.CollectOutputs {
		return common.NullDevice
	}
	return stepOutputPath
}

// ReadStepOutput implements types.StepOutputCollector.
func (e *kube) ReadStepOutput(ctx context.Context, step *types.Step, _ string) ([]byte, error) {
	podName, err := stepToPodName(step)
	if err != nil {
		return nil, err
	}
	pod, err := e.client.CoreV1().Pods(e.config.GetNamespace(step.OrgID)).Get(ctx, podName, meta_v1.GetOptions{})
	if err != nil {
		return nil, err
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.Name != podName {
			continue
		}
		if cs.State.Terminated == nil {
			return nil, fmt.Errorf("container %s/%s has not terminated", podName, cs.Name)
		}
		// The kubelet keeps only the last 4096 bytes of the file and does not
		// say when it cut it. A cut file would lose its first lines, or turn
		// the body of a multi-line value into keys, so a message that may
		// have been cut is rejected.
		if len(cs.State.Terminated.Message) >= types.MaxStepOutputSize {
			return nil, fmt.Errorf("$%s must be smaller than %d bytes on Kubernetes, it may have been truncated", types.StepOutputEnv, types.MaxStepOutputSize)
		}
		return []byte(cs.State.Terminated.Message), nil
	}
	return nil, fmt.Errorf("no container status found for pod %s", podName)
}
