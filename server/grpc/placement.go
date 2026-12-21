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
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"codefloe.com/crowci/crow/v7/pipeline"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/queue"
)

const (
	// The web UI calls an agent offline after five minutes without contact.
	agentOfflineAfter = 5 * time.Minute
	// A pending task is listed every few seconds and a fleet can be large, so
	// only this many names are sent per task.
	placementAgentNames = 3
)

// PlacementChecker explains why a pending task has no agent yet.
// It rebuilds the filter each agent polls with and runs the scheduler's own
// label matching, so the explanation cannot disagree with the scheduler.
type PlacementChecker struct {
	agents      []placementAgent
	autoscalers []*model.Autoscaler
	byLabels    map[string]*model.QueuePlacement
}

type placementAgent struct {
	name     string
	accepts  queue.FilterFn
	online   bool
	disabled bool
	full     bool
}

// NewPlacementChecker takes the enabled autoscalers and the running task count
// by agent ID, along with the agents.
func NewPlacementChecker(agents []*model.Agent, autoscalers []*model.Autoscaler, running map[int64]int, now time.Time) *PlacementChecker {
	checker := &PlacementChecker{byLabels: make(map[string]*model.QueuePlacement)}
	for _, autoscaler := range autoscalers {
		if autoscaler.IsHealthy() {
			checker.autoscalers = append(checker.autoscalers, autoscaler)
		}
	}
	hostHasRoom := queue.HostHasRoom(agents, running)
	for _, agent := range agents {
		checker.agents = append(checker.agents, placementAgent{
			name:    agent.Name,
			accepts: AgentFilter(agent),
			online: agent.WorkflowPollingHealthy && agent.LastContact > 0 &&
				now.Sub(time.Unix(agent.LastContact, 0)) < agentOfflineAfter,
			disabled: agent.NoSchedule,
			// An agent draining for a restart comes back, like one with no free slot.
			full: agent.RestartRequested || (agent.Capacity > 0 && running[agent.ID] >= int(agent.Capacity)) || !hostHasRoom(agent.ID),
		})
	}
	return checker
}

// AgentFilter rebuilds the filter an agent polls with from its stored record,
// so the database queue can tell which tasks agents connected to other server
// instances accept. It does not log rejections.
func AgentFilter(agent *model.Agent) queue.FilterFn {
	return newFilterFunc(agentPollFilter(agent), agent.CustomLabels, agent.Priority, zerolog.Nop())
}

// agentPollFilter rebuilds the filter an agent sends when it polls, see
// cmd/agent/core and RPC.Next.
func agentPollFilter(agent *model.Agent) rpc.Filter {
	labels := map[string]string{
		pipeline.LabelFilterHostname: agent.Hostname,
		pipeline.LabelFilterPlatform: agent.Platform,
		pipeline.LabelFilterBackend:  agent.Backend,
		pipeline.LabelFilterAgent:    agent.Name,
		pipeline.LabelFilterRepo:     "*",
	}
	maps.Copy(labels, agent.CustomLabels)
	filter := migrateFilterLabels(rpc.Filter{Labels: labels})
	// GetServerLabels cannot fail today; it only returns an error for its callers' sake.
	if serverLabels, err := agent.GetServerLabels(); err == nil {
		maps.Copy(filter.Labels, serverLabels)
	}
	return filter
}

// Check returns why the task has no agent, or nil when a free agent can take it.
func (c *PlacementChecker) Check(task *model.Task) *model.QueuePlacement {
	key := labelsKey(task.Labels)
	placement, cached := c.byLabels[key]
	if !cached {
		placement = c.check(task)
		c.byLabels[key] = placement
	}
	return placement
}

func (c *PlacementChecker) check(task *model.Task) *model.QueuePlacement {
	var offline, disabled, busy []string
	for _, agent := range c.agents {
		if accepted, _, _ := agent.accepts(task); !accepted {
			continue
		}
		switch {
		case agent.disabled:
			disabled = append(disabled, agent.name)
		case !agent.online:
			offline = append(offline, agent.name)
		case agent.full:
			busy = append(busy, agent.name)
		default:
			return nil
		}
	}

	if len(busy) > 0 {
		return newPlacement(model.PlacementAgentsBusy, busy)
	}
	for _, autoscaler := range c.autoscalers {
		if autoscaler.CanProvision(task.Labels) {
			return newPlacement(model.PlacementAutoscaler, []string{autoscaler.Name})
		}
	}
	switch {
	case len(offline) > 0:
		return newPlacement(model.PlacementAgentsOffline, offline)
	case len(disabled) > 0:
		return newPlacement(model.PlacementAgentsDisabled, disabled)
	}
	return &model.QueuePlacement{Reason: model.PlacementNoAgent, MissingLabels: c.missingLabels(task)}
}

func newPlacement(reason string, agents []string) *model.QueuePlacement {
	slices.Sort(agents)
	count := len(agents)
	return &model.QueuePlacement{Reason: reason, AgentCount: count, Agents: agents[:min(count, placementAgentNames)]}
}

// missingLabels finds the labels no agent satisfies on its own. An empty result
// from that means every label exists somewhere but on no single agent, in which
// case all the labels the scheduler compares are the requirement.
func (c *PlacementChecker) missingLabels(task *model.Task) map[string]string {
	required := make(map[string]string, len(task.Labels))
	missing := make(map[string]string)
	for label, value := range task.Labels {
		if value == "" || (model.IsReservedAgentLabel(label) && label != pipeline.LabelOrgID && label != pipeline.LabelRepoFullName) {
			continue
		}
		required[label] = value
		probe := &model.Task{ID: task.ID, Labels: map[string]string{label: value}}
		if !c.anyAccepts(probe) {
			missing[label] = value
		}
	}
	if len(missing) > 0 {
		return missing
	}
	return required
}

func (c *PlacementChecker) anyAccepts(task *model.Task) bool {
	for _, agent := range c.agents {
		if accepted, _, _ := agent.accepts(task); accepted {
			return true
		}
	}
	return false
}

// labelsKey identifies a label set; tasks of one repo usually share theirs.
func labelsKey(labels map[string]string) string {
	keys := slices.Sorted(maps.Keys(labels))
	var key strings.Builder
	for _, label := range keys {
		key.WriteString(label)
		key.WriteByte('=')
		key.WriteString(labels[label])
		key.WriteByte('\n')
	}
	return key.String()
}
