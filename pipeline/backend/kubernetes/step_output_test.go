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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

func TestStepOutputTerminationMessage(t *testing.T) {
	step := &types.Step{Name: "version", UUID: "01kstepoutput", CollectOutputs: true, Environment: map[string]string{}}
	podName, err := stepToPodName(step)
	require.NoError(t, err)

	container, err := podContainer(step, podName, "linux", BackendOptions{}, "", nativeSecretsProcessor{}, nil)
	require.NoError(t, err)
	assert.Equal(t, stepOutputPath, container.TerminationMessagePath)
	assert.Equal(t, v1.TerminationMessageReadFile, container.TerminationMessagePolicy)

	other, err := podContainer(&types.Step{Name: "build", UUID: "01kbuild", Environment: map[string]string{}}, "build", "linux", BackendOptions{}, "", nativeSecretsProcessor{}, nil)
	require.NoError(t, err)
	assert.Empty(t, other.TerminationMessagePath)

	client := fake.NewClientset(&v1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: podName, Namespace: "crow"},
		Status: v1.PodStatus{ContainerStatuses: []v1.ContainerStatus{{
			Name:  podName,
			State: v1.ContainerState{Terminated: &v1.ContainerStateTerminated{Message: "tag=1.2.3\n"}},
		}}},
	})
	engine := &kube{client: client, config: &config{Namespace: "crow"}}

	assert.Equal(t, stepOutputPath, engine.StepOutputPath(step, "task"))
	assert.Equal(t, "/dev/null", engine.StepOutputPath(&types.Step{}, "task"))

	data, err := engine.ReadStepOutput(context.Background(), step, "task")
	require.NoError(t, err)
	assert.Equal(t, "tag=1.2.3\n", string(data))
}

func TestStepOutputRejectsTruncatedMessage(t *testing.T) {
	step := &types.Step{Name: "version", UUID: "01kstepoutput", CollectOutputs: true}
	podName, err := stepToPodName(step)
	require.NoError(t, err)
	client := fake.NewClientset(&v1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: podName, Namespace: "crow"},
		Status: v1.PodStatus{ContainerStatuses: []v1.ContainerStatus{{
			Name:  podName,
			State: v1.ContainerState{Terminated: &v1.ContainerStateTerminated{Message: strings.Repeat("x", types.MaxStepOutputSize)}},
		}}},
	})
	engine := &kube{client: client, config: &config{Namespace: "crow"}}
	_, err = engine.ReadStepOutput(context.Background(), step, "task")
	require.ErrorContains(t, err, "truncated")
}
