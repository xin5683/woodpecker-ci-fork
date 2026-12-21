// Copyright 2026 Crow CI Authors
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

package grpc

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"codefloe.com/crowci/crow/v7/pipeline"
	"codefloe.com/crowci/crow/v7/server/model"
)

func TestPlacementCheck(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)

	linuxAgent := func(mutate ...func(*model.Agent)) *model.Agent {
		agent := &model.Agent{
			ID: 1, Name: "linux-01", Hostname: "linux-01", Platform: "linux/amd64", Backend: "docker",
			Capacity: 2, LastContact: now.Unix() - 10, WorkflowPollingHealthy: true,
		}
		for _, m := range mutate {
			m(agent)
		}
		return agent
	}
	linuxTask := map[string]string{pipeline.LabelOrgID: "7", pipeline.LabelRepoFullName: "acme/app", pipeline.LabelRepoName: "app", "platform": "linux/amd64"}
	withLabel := func(key, value string) map[string]string {
		labels := map[string]string{key: value}
		for k, v := range linuxTask {
			labels[k] = v
		}
		return labels
	}
	pool := &model.Autoscaler{Name: "pool", OrgID: model.IDNotSet, Enabled: true, MaxAgents: 5, LastContact: time.Now().Unix(), AgentLabels: map[string]string{"gpu": "nvidia", "platform": "linux/amd64"}}

	tests := []struct {
		name        string
		agents      []*model.Agent
		autoscalers []*model.Autoscaler
		running     map[int64]int
		labels      map[string]string
		want        *model.QueuePlacement
	}{
		{
			name:   "a free agent takes the task",
			agents: []*model.Agent{linuxAgent()},
			labels: linuxTask,
		},
		{
			name:    "all accepting agents are full",
			agents:  []*model.Agent{linuxAgent()},
			running: map[int64]int{1: 2},
			labels:  linuxTask,
			want:    &model.QueuePlacement{Reason: model.PlacementAgentsBusy, AgentCount: 1, Agents: []string{"linux-01"}},
		},
		{
			name:   "an agent draining for a restart counts as busy",
			agents: []*model.Agent{linuxAgent(func(a *model.Agent) { a.RestartRequested = true })},
			labels: linuxTask,
			want:   &model.QueuePlacement{Reason: model.PlacementAgentsBusy, AgentCount: 1, Agents: []string{"linux-01"}},
		},
		{
			name: "the shared host has no room left",
			agents: []*model.Agent{linuxAgent(func(a *model.Agent) {
				a.HostGroup, a.HostBudgetMem, a.WorkflowMem = "host-1", 1024, 1024
				a.Capacity = 4
			})},
			running: map[int64]int{1: 1},
			labels:  linuxTask,
			want:    &model.QueuePlacement{Reason: model.PlacementAgentsBusy, AgentCount: 1, Agents: []string{"linux-01"}},
		},
		{
			name:   "the only accepting agent is offline",
			agents: []*model.Agent{linuxAgent(func(a *model.Agent) { a.LastContact = now.Unix() - 3600 })},
			labels: linuxTask,
			want:   &model.QueuePlacement{Reason: model.PlacementAgentsOffline, AgentCount: 1, Agents: []string{"linux-01"}},
		},
		{
			name:   "an agent that stopped polling counts as offline",
			agents: []*model.Agent{linuxAgent(func(a *model.Agent) { a.WorkflowPollingHealthy = false })},
			labels: linuxTask,
			want:   &model.QueuePlacement{Reason: model.PlacementAgentsOffline, AgentCount: 1, Agents: []string{"linux-01"}},
		},
		{
			name:   "the only accepting agent is disabled",
			agents: []*model.Agent{linuxAgent(func(a *model.Agent) { a.NoSchedule = true })},
			labels: linuxTask,
			want:   &model.QueuePlacement{Reason: model.PlacementAgentsDisabled, AgentCount: 1, Agents: []string{"linux-01"}},
		},
		{
			name:   "no agent has the custom label",
			agents: []*model.Agent{linuxAgent()},
			labels: withLabel("gpu", "nvidia"),
			want:   &model.QueuePlacement{Reason: model.PlacementNoAgent, MissingLabels: map[string]string{"gpu": "nvidia"}},
		},
		{
			name:   "a custom label with another value does not match",
			agents: []*model.Agent{linuxAgent(func(a *model.Agent) { a.CustomLabels = map[string]string{"gpu": "amd"} })},
			labels: withLabel("gpu", "nvidia"),
			want:   &model.QueuePlacement{Reason: model.PlacementNoAgent, MissingLabels: map[string]string{"gpu": "nvidia"}},
		},
		{
			name: "labels that exist only on separate agents are all required",
			agents: []*model.Agent{
				linuxAgent(func(a *model.Agent) { a.CustomLabels = map[string]string{"gpu": "nvidia"}; a.Platform = "linux/arm64" }),
				linuxAgent(func(a *model.Agent) { a.Name = "linux-02" }),
			},
			labels: withLabel("gpu", "nvidia"),
			want: &model.QueuePlacement{Reason: model.PlacementNoAgent, MissingLabels: map[string]string{
				"gpu": "nvidia", "platform": "linux/amd64", pipeline.LabelOrgID: "7", pipeline.LabelRepoFullName: "acme/app",
			}},
		},
		{
			name:   "an agent scoped to another org cannot run the task",
			agents: []*model.Agent{linuxAgent(func(a *model.Agent) { a.OrgIDs = []int64{8} })},
			labels: linuxTask,
			want:   &model.QueuePlacement{Reason: model.PlacementNoAgent, MissingLabels: map[string]string{pipeline.LabelOrgID: "7"}},
		},
		{
			name:   "an agent scoped to the task's org runs it",
			agents: []*model.Agent{linuxAgent(func(a *model.Agent) { a.OrgIDs = []int64{7} })},
			labels: linuxTask,
		},
		{
			name:   "an agent limited to another repo cannot run the task",
			agents: []*model.Agent{linuxAgent(func(a *model.Agent) { a.CustomLabels = map[string]string{"repo": "acme/other"} })},
			labels: linuxTask,
			want:   &model.QueuePlacement{Reason: model.PlacementNoAgent, MissingLabels: map[string]string{pipeline.LabelRepoFullName: "acme/app"}},
		},
		{
			name:   "the agent label selects an agent by name",
			agents: []*model.Agent{linuxAgent()},
			labels: withLabel("agent", "linux-01"),
		},
		{
			name:        "an autoscaler can start a missing agent",
			agents:      []*model.Agent{linuxAgent()},
			autoscalers: []*model.Autoscaler{pool},
			labels:      withLabel("gpu", "nvidia"),
			want:        &model.QueuePlacement{Reason: model.PlacementAutoscaler, AgentCount: 1, Agents: []string{"pool"}},
		},
		{
			name:        "an autoscaler without contact starts nothing",
			agents:      []*model.Agent{linuxAgent()},
			autoscalers: []*model.Autoscaler{{Name: "dead", OrgID: model.IDNotSet, Enabled: true, MaxAgents: 5, AgentLabels: pool.AgentLabels}},
			labels:      withLabel("gpu", "nvidia"),
			want:        &model.QueuePlacement{Reason: model.PlacementNoAgent, MissingLabels: map[string]string{"gpu": "nvidia"}},
		},
		{
			name:   "no agents at all",
			labels: linuxTask,
			want: &model.QueuePlacement{Reason: model.PlacementNoAgent, MissingLabels: map[string]string{
				"platform": "linux/amd64", pipeline.LabelOrgID: "7", pipeline.LabelRepoFullName: "acme/app",
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checker := NewPlacementChecker(tt.agents, tt.autoscalers, tt.running, now)
			assert.Equal(t, tt.want, checker.Check(&model.Task{ID: "1", Labels: tt.labels}))
		})
	}
}

func TestPlacementCheckBoundsAgentNames(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	agents := make([]*model.Agent, 0, 5)
	for i := range 5 {
		agents = append(agents, &model.Agent{ID: int64(i + 1), Name: fmt.Sprintf("agent-%d", 5-i), Capacity: 1, Platform: "linux/amd64", LastContact: now.Unix(), WorkflowPollingHealthy: true})
	}
	running := map[int64]int{1: 1, 2: 1, 3: 1, 4: 1, 5: 1}

	got := NewPlacementChecker(agents, nil, running, now).Check(&model.Task{ID: "1", Labels: map[string]string{"platform": "linux/amd64"}})

	assert.Equal(t, &model.QueuePlacement{Reason: model.PlacementAgentsBusy, AgentCount: 5, Agents: []string{"agent-1", "agent-2", "agent-3"}}, got)
}

// The rebuilt filter must accept what the filter of a polling agent accepts, or
// the page would call a schedulable task unschedulable.
func TestAgentPollFilterMatchesThePollPath(t *testing.T) {
	agent := &model.Agent{Name: "a", Hostname: "host", Platform: "linux/amd64", Backend: "docker", OrgIDs: []int64{7}, CustomLabels: map[string]string{"pool": "fast"}}

	got := agentPollFilter(agent).Labels

	assert.Equal(t, map[string]string{
		"hostname": "host", "platform": "linux/amd64", "backend": "docker", "agent": "a", "pool": "fast",
		pipeline.LabelRepoFullName: "*", pipeline.LabelOrgID: "7",
	}, got)
}

func BenchmarkPlacementCheck(b *testing.B) {
	now := time.Unix(1_800_000_000, 0)
	agents := make([]*model.Agent, 0, 100)
	for i := range 100 {
		agents = append(agents, &model.Agent{ID: int64(i + 1), Name: fmt.Sprintf("a%d", i), Platform: "linux/amd64", Capacity: 1, LastContact: now.Unix(), WorkflowPollingHealthy: true})
	}
	running := make(map[int64]int, 100)
	for _, agent := range agents {
		running[agent.ID] = 1
	}
	tasks := make([]*model.Task, 0, 1000)
	for i := range 1000 {
		tasks = append(tasks, &model.Task{ID: fmt.Sprint(i), Labels: map[string]string{
			pipeline.LabelRepoFullName: fmt.Sprintf("acme/app-%d", i%50), pipeline.LabelOrgID: "7", "platform": "linux/amd64", pipeline.LabelBranch: "main",
		}})
	}

	for b.Loop() {
		checker := NewPlacementChecker(agents, nil, running, now)
		for _, task := range tasks {
			checker.Check(task)
		}
	}
}
