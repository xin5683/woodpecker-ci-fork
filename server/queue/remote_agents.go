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

package queue

import (
	"sync"
	"time"

	"codefloe.com/crowci/crow/v7/server/model"
)

const (
	// A task the scheduler would rather give to an agent polling another
	// server waits this long for that server to take it. After that, this
	// server assigns it to its own agents, so a task cannot wait forever on an
	// agent that does not poll after all.
	remoteAgentDeferral = 10 * time.Second

	// An agent counts as online for cross-server scheduling while its last
	// health report is at most this old. Agents report every 10 seconds.
	remoteAgentContactTimeout = 30 * time.Second
)

// AgentFilterFn rebuilds the filter an agent polls with from its stored
// record. The database queue uses it to see which tasks agents connected to
// other server instances would accept. The filter lives in the grpc package,
// which imports this one, so it is injected through Config.
type AgentFilterFn func(agent *model.Agent) FilterFn

// remoteAgent is an online agent with a free slot that has no poller on this
// server instance, so another instance may hand it work.
type remoteAgent struct {
	id       int64
	capacity int
	accepts  FilterFn
}

// loadAware reports whether the strategy picks agents by load, the only
// strategies where agents on other servers change the choice.
func (s Strategy) loadAware() bool {
	switch s.orDefault() {
	case StrategyLeastLoaded, StrategyPack:
		return true
	default:
		return false
	}
}

// remoteAgents returns the agents that may take work through another server
// instance: online, schedulable, with a known capacity and a free slot, and
// without a poller on this instance. It returns nil when the queue cannot
// rebuild agent filters.
func (q *DatabaseQueue) remoteAgents(agents []*model.Agent, local map[int64]bool, running map[int64]int, now time.Time) []remoteAgent {
	if q.agentFilter == nil || !q.strategy.loadAware() {
		return nil
	}
	var remotes []remoteAgent
	for _, agent := range agents {
		if agent == nil || local[agent.ID] {
			continue
		}
		if agent.NoSchedule || agent.RestartRequested || agent.Retired || !agent.WorkflowPollingHealthy {
			continue
		}
		if agent.LastContact <= 0 || now.Sub(time.Unix(agent.LastContact, 0)) > remoteAgentContactTimeout {
			continue
		}
		if agent.Capacity <= 0 || running[agent.ID] >= int(agent.Capacity) {
			continue
		}
		if agent.MaxLifetimeWorkflows > 0 && agent.WorkflowsClaimed >= agent.MaxLifetimeWorkflows {
			continue
		}
		accepts := q.agentFilter(agent)
		if accepts == nil {
			continue
		}
		remotes = append(remotes, remoteAgent{id: agent.ID, capacity: int(agent.Capacity), accepts: accepts})
	}
	return remotes
}

// deferralTracker remembers since when tasks have been left for agents on
// other server instances.
type deferralTracker struct {
	mu      sync.Mutex
	waiting map[string]time.Time
	now     func() time.Time
}

// wait records that the task is left for another server and reports whether
// it may still wait, that is whether remoteAgentDeferral has not passed yet.
func (t *deferralTracker) wait(taskID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.waiting == nil {
		t.waiting = make(map[string]time.Time)
	}
	now := t.clock()
	since, ok := t.waiting[taskID]
	if !ok {
		t.waiting[taskID] = now
		return true
	}
	return now.Sub(since) < remoteAgentDeferral
}

// done forgets a task, for example once it was assigned.
func (t *deferralTracker) done(taskID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.waiting, taskID)
}

// prune forgets tasks that are no longer waiting in the queue.
func (t *deferralTracker) prune(pending map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.waiting {
		if !pending[id] {
			delete(t.waiting, id)
		}
	}
}

func (t *deferralTracker) clock() time.Time {
	if t.now != nil {
		return t.now()
	}
	return time.Now()
}
