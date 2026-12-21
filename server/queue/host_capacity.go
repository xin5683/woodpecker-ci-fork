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
	"math"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
)

const (
	// The agents' host capacities are reused between assignment passes for
	// this long. They only change when a host file is edited.
	hostAgentCacheTTL = 5 * time.Second

	// A task may wait this long for room on a host while smaller tasks keep
	// filling it. After that the host takes no other task until the waiting
	// one fits, so large workflows cannot starve.
	hostBackfillTimeout = 5 * time.Minute
)

// agentReservation is what one workflow of an agent reserves from the budget
// of its host group.
type agentReservation struct {
	group string
	mem   int64
	cpu   int64 // milli CPUs
}

// hostResources is an amount of memory and milli CPUs. As a budget, zero
// means unlimited. As usage, workflows counts the workflows reserving it.
type hostResources struct {
	mem       int64
	cpu       int64
	workflows int
}

// hostCapacity tracks, for one assignment pass, how much of each host group's
// budget the running workflows reserve. Agents in the same host group, see
// model.HostGroups, share one budget, so together they cannot overload the
// host. A nil *hostCapacity limits nothing.
type hostCapacity struct {
	agents  map[int64]agentReservation
	budgets map[string]hostResources
	used    map[string]*hostResources
	// held marks groups that take no further task in this pass because an
	// older task has waited too long for room on them.
	held map[string]bool
	// blind maps agents that report no host group although their machine has
	// one to that group. They do not see the host file, so they get no work:
	// otherwise an agent could opt out of the budget just by not seeing the
	// file. What they already run still counts against the group.
	blind map[int64]string
}

// newHostCapacity builds the pass state from the agents' reported capacities
// and the number of workflows running per agent, and logs the agents that get
// no work because they do not see their machine's host file. It returns nil
// when no agent is part of a host group, which keeps scheduling unchanged.
func newHostCapacity(agents []*model.Agent, runningPerAgent map[int64]int) *hostCapacity {
	h := buildHostCapacity(agents, runningPerAgent)
	if h != nil {
		for _, a := range agents {
			if group, ok := h.blind[a.ID]; ok {
				warnBlindAgent(a, group)
			}
		}
	}
	return h
}

// buildHostCapacity is newHostCapacity without the logging.
// HostHasRoom returns a check for whether the host of an agent has room for one
// more workflow right now, as the scheduler decides it. Unlike a scheduling pass
// it logs nothing, so asking from a page refresh leaves the log alone.
func HostHasRoom(agents []*model.Agent, runningPerAgent map[int64]int) func(agentID int64) bool {
	return buildHostCapacity(agents, runningPerAgent).fits
}

func buildHostCapacity(agents []*model.Agent, runningPerAgent map[int64]int) *hostCapacity {
	h := &hostCapacity{
		agents:  make(map[int64]agentReservation),
		budgets: make(map[string]hostResources),
		used:    make(map[string]*hostResources),
		held:    make(map[string]bool),
		blind:   make(map[int64]string),
	}
	groups := model.NewHostGroups(agents)
	// floors holds the largest reservation the agents setting a group's budget
	// report. Agents that join a group without setting its budget are charged
	// at least that much, so under-reporting their own reservation cannot
	// sneak workflows past the budget.
	floors := make(map[string]agentReservation)
	var untrusted []int64
	for _, a := range agents {
		if group := groups.Missed(a); group != "" {
			h.blind[a.ID] = group
			continue
		}
		key := groups.Key(a)
		if key == "" {
			continue
		}
		h.agents[a.ID] = agentReservation{group: key, mem: a.WorkflowMem, cpu: a.WorkflowMilliCPUs}
		if h.used[key] == nil {
			h.used[key] = &hostResources{}
		}
		if !groups.SetsBudget(a) {
			untrusted = append(untrusted, a.ID)
			continue
		}
		trusted := floors[key]
		floors[key] = agentReservation{group: key, mem: max(trusted.mem, a.WorkflowMem), cpu: max(trusted.cpu, a.WorkflowMilliCPUs)}
		// Agents normally read the same host file, but one that has not picked
		// up an edit yet can report an older budget. The smallest one wins.
		b := h.budgets[key]
		b.mem = minBudget(b.mem, a.HostBudgetMem)
		b.cpu = minBudget(b.cpu, a.HostBudgetMilliCPUs)
		h.budgets[key] = b
	}
	if len(h.agents) == 0 && len(h.blind) == 0 {
		return nil
	}
	for _, id := range untrusted {
		r := h.agents[id]
		floor := floors[r.group]
		h.agents[id] = agentReservation{group: r.group, mem: max(r.mem, floor.mem), cpu: max(r.cpu, floor.cpu)}
	}
	// A blind agent reserves nothing itself, so each of its workflows counts
	// as the largest reservation in its group.
	largest := make(map[string]agentReservation)
	for _, r := range h.agents {
		l := largest[r.group]
		largest[r.group] = agentReservation{group: r.group, mem: max(l.mem, r.mem), cpu: max(l.cpu, r.cpu)}
	}
	for agentID, running := range runningPerAgent {
		for range running {
			if group, ok := h.blind[agentID]; ok {
				h.book(largest[group])
				continue
			}
			h.reserve(agentID)
		}
	}
	h.bookOtherServers(agents, groups)
	return h
}

// bookOtherServers adds what agents of other Crow servers run on each host.
// Every agent with a host file records what it runs in the host's usage
// ledger and reports the entries of the other agents in its group. Entries of
// this server's own agents are already counted from the queue, so only the
// rest is added. Reports count only from agents that may set the group's
// budget, so a scoped agent cannot throttle an admin's group with made-up
// entries. Agents of one server report the same entries, so each entry counts
// once, at the most anyone reported for it.
func (h *hostCapacity) bookOtherServers(agents []*model.Agent, groups model.HostGroups) {
	// Entries of this server's agents are skipped, but only for instances of
	// agents trusted with the same group: otherwise a scoped agent could claim
	// another server's instance as its own and have its workflows ignored.
	own := make(map[string]map[string]bool)
	for _, a := range agents {
		key := groups.Key(a)
		if key == "" || a.HostInstance == "" || !groups.SetsBudget(a) {
			continue
		}
		if own[key] == nil {
			own[key] = make(map[string]bool)
		}
		own[key][a.HostInstance] = true
	}
	others := make(map[string]map[string]rpc.HostUsage)
	for _, a := range agents {
		key := groups.Key(a)
		if key == "" || !groups.SetsBudget(a) {
			continue
		}
		for _, u := range a.HostUsage {
			if u.Instance == "" || own[key][u.Instance] || u.Workflows <= 0 {
				continue
			}
			u = clampUsage(u, h.budgets[key])
			if others[key] == nil {
				others[key] = make(map[string]rpc.HostUsage)
			}
			if prev, ok := others[key][u.Instance]; !ok || u.Workflows > prev.Workflows {
				others[key][u.Instance] = u
			}
		}
	}
	for key, entries := range others {
		used := h.used[key]
		if used == nil {
			continue
		}
		for _, u := range entries {
			used.mem = saturatingAdd(used.mem, u.Mem)
			used.cpu = saturatingAdd(used.cpu, u.MilliCPUs)
			used.workflows += int(u.Workflows)
		}
	}
}

// HostSummaries returns the budget of each host group and what the running
// workflows reserve from it, counted the way the scheduler counts them:
// including the workflows of agents that do not see the host file and of
// agents of other Crow servers. They are keyed by model.HostGroups.Key.
func HostSummaries(agents []*model.Agent, runningPerAgent map[int64]int) map[string]model.HostSummary {
	h := buildHostCapacity(agents, runningPerAgent)
	if h == nil {
		return nil
	}
	members := make(map[string][]*model.Agent)
	for _, a := range agents {
		if a == nil {
			continue
		}
		if group, ok := h.blind[a.ID]; ok {
			members[group] = append(members[group], a)
		} else if r, ok := h.agents[a.ID]; ok {
			members[r.group] = append(members[r.group], a)
		}
	}
	summaries := make(map[string]model.HostSummary, len(h.used))
	for key, used := range h.used {
		budget := h.budgets[key]
		summaries[key] = model.HostSummary{
			Name:            hostName(members[key]),
			BudgetMem:       budget.mem,
			BudgetMilliCPUs: budget.cpu,
			UsedMem:         used.mem,
			UsedMilliCPUs:   used.cpu,
			Workflows:       used.workflows,
			Agents:          len(members[key]),
		}
	}
	return summaries
}

// containerHostname matches the hostname Docker gives a container, the start
// of its id, which names the container rather than the host.
var containerHostname = regexp.MustCompile(`^[0-9a-f]{12}$`)

// hostName names a host group: the id from the host file or, when the file
// sets none and the id is the machine id, the host's hostname as the agents'
// backends see it. Agents predating that only report their own hostname,
// which names the host when all of them agree on it.
func hostName(members []*model.Agent) string {
	for _, a := range members {
		if a.HostGroup != "" && a.HostGroup != a.HostMachine {
			return a.HostGroup
		}
	}
	for _, a := range members {
		if a.HostMachineName != "" {
			return a.HostMachineName
		}
	}
	hostname := ""
	for _, a := range members {
		if a.Hostname == "" || containerHostname.MatchString(a.Hostname) {
			continue
		}
		if hostname != "" && hostname != a.Hostname {
			return ""
		}
		hostname = a.Hostname
	}
	return hostname
}

// maxLedgerWorkflows caps the workflows one ledger entry may claim. Entries
// come from a directory every agent on the host can write to, so their
// numbers are not trusted.
const maxLedgerWorkflows = 1 << 16

// clampUsage bounds a ledger entry so made-up numbers cannot overflow the
// sums: no entry counts for more than the whole budget.
func clampUsage(u rpc.HostUsage, budget hostResources) rpc.HostUsage {
	u.Workflows = min(u.Workflows, maxLedgerWorkflows)
	if budget.mem > 0 {
		u.Mem = min(u.Mem, budget.mem)
	}
	if budget.cpu > 0 {
		u.MilliCPUs = min(u.MilliCPUs, budget.cpu)
	}
	u.Mem = max(u.Mem, 0)
	u.MilliCPUs = max(u.MilliCPUs, 0)
	return u
}

// saturatingAdd adds non-negative a and b, stopping at the largest int64
// instead of wrapping around to a negative number.
func saturatingAdd(a, b int64) int64 {
	if b > math.MaxInt64-a {
		return math.MaxInt64
	}
	return a + b
}

// minBudget returns the smaller of two budgets where zero means unlimited.
func minBudget(a, b int64) int64 {
	switch {
	case a <= 0:
		return b
	case b <= 0:
		return a
	default:
		return min(a, b)
	}
}

// group returns the host group of an agent, empty when it has none.
func (h *hostCapacity) group(agentID int64) string {
	if h == nil {
		return ""
	}
	return h.agents[agentID].group
}

// fits reports whether one more workflow of the agent fits its host budget.
// Agents outside a host group always fit, and so does any workflow on an idle
// host.
func (h *hostCapacity) fits(agentID int64) bool {
	if h == nil {
		return true
	}
	if _, ok := h.blind[agentID]; ok {
		return false
	}
	r, ok := h.agents[agentID]
	if !ok {
		return true
	}
	if h.held[r.group] {
		return false
	}
	b, used := h.budgets[r.group], h.used[r.group]
	// A workflow larger than the whole budget would otherwise never run, and
	// would hold its host forever once it waited long enough. It runs alone.
	if used.workflows == 0 {
		return true
	}
	if b.mem > 0 && used.mem+r.mem > b.mem {
		return false
	}
	if b.cpu > 0 && used.cpu+r.cpu > b.cpu {
		return false
	}
	return true
}

// reserve books one workflow of the agent against its host budget.
func (h *hostCapacity) reserve(agentID int64) {
	if h == nil {
		return
	}
	r, ok := h.agents[agentID]
	if !ok {
		return
	}
	h.book(r)
}

// book adds one workflow with the reservation to its group's usage.
func (h *hostCapacity) book(r agentReservation) {
	used := h.used[r.group]
	if used == nil {
		return
	}
	used.mem += r.mem
	used.cpu += r.cpu
	used.workflows++
}

// over reports whether the workflows reserved on the agent's host exceed its
// budget. A single workflow never does, matching fits on an idle host.
func (h *hostCapacity) over(agentID int64) bool {
	if h == nil {
		return false
	}
	r, ok := h.agents[agentID]
	if !ok {
		return false
	}
	b, used := h.budgets[r.group], h.used[r.group]
	if used.workflows <= 1 {
		return false
	}
	return (b.mem > 0 && used.mem > b.mem) || (b.cpu > 0 && used.cpu > b.cpu)
}

// load returns how full the agent's host is, as the larger of its memory and
// CPU fractions, and whether the agent is in a host group at all.
func (h *hostCapacity) load(agentID int64) (float64, bool) {
	if h == nil {
		return 0, false
	}
	r, ok := h.agents[agentID]
	if !ok {
		return 0, false
	}
	b, used := h.budgets[r.group], h.used[r.group]
	var load float64
	if b.mem > 0 {
		load = max(load, float64(used.mem)/float64(b.mem))
	}
	if b.cpu > 0 {
		load = max(load, float64(used.cpu)/float64(b.cpu))
	}
	return load, true
}

// hold stops the groups from taking any further task in this pass.
func (h *hostCapacity) hold(groups []string) {
	if h == nil {
		return
	}
	for _, g := range groups {
		h.held[g] = true
	}
}

// hostLoad is the load the scheduler balances on: how full the agent's host
// is, falling back to the agent's own slot usage when it has no host group.
func (h *hostCapacity) hostLoad(agentID int64, running, capacity int) float64 {
	if load, ok := h.load(agentID); ok {
		return load
	}
	if capacity <= 0 {
		return 0
	}
	return float64(running) / float64(capacity)
}

// blindWarnInterval limits how often the server logs that an agent does not
// see the host file of its machine.
const blindWarnInterval = 10 * time.Minute

var (
	blindWarnedMu sync.Mutex
	blindWarned   = make(map[int64]time.Time)
)

// warnBlindAgent logs, at most every blindWarnInterval per agent, that the
// agent gets no work because it does not see its machine's host file.
func warnBlindAgent(a *model.Agent, group string) {
	blindWarnedMu.Lock()
	defer blindWarnedMu.Unlock()
	if time.Since(blindWarned[a.ID]) < blindWarnInterval {
		return
	}
	blindWarned[a.ID] = time.Now()
	log.Warn().Int64("agent_id", a.ID).Str("agent", a.Name).Str("host_group", group).
		Msg("agent reports no host group although its machine has one, so it does not see the host file and gets no work until it does")
}

// hostAgentGeneration is bumped whenever an agent's host capacity may have
// changed, which makes every hostAgentCache refresh on its next use.
var hostAgentGeneration atomic.Int64

// InvalidateHostCapacities makes the queue reload the agents' host capacities
// before its next assignment. Call it when an agent registers or reports a
// changed host capacity: otherwise workflows assigned right after an agent
// connects would be scheduled on capacities that do not include it yet.
func InvalidateHostCapacities() {
	hostAgentGeneration.Add(1)
}

// hostAgentCache caches the agent list the host capacities are built from, so
// an assignment pass does not hit the database for it every time.
type hostAgentCache struct {
	mu         sync.Mutex
	agents     []*model.Agent
	fetched    time.Time
	generation int64
}

// get returns the cached agents, refreshing them once they are older than
// hostAgentCacheTTL or InvalidateHostCapacities was called. A failed refresh
// keeps the previous list.
func (c *hostAgentCache) get(s store.Store) []*model.Agent {
	c.mu.Lock()
	defer c.mu.Unlock()
	generation := hostAgentGeneration.Load()
	if s == nil || (time.Since(c.fetched) < hostAgentCacheTTL && c.generation == generation) {
		return c.agents
	}
	agents, err := s.AgentList(&model.AgentListOptions{ListOptions: model.ListOptions{All: true}})
	if err != nil {
		log.Error().Err(err).Msg("failed to list agents for host capacities")
		return c.agents
	}
	c.agents = agents
	c.fetched = time.Now()
	c.generation = generation
	return agents
}

// backfillTracker remembers since when tasks have been waiting only because
// their hosts are full, so a long-waiting task can hold its hosts.
type backfillTracker struct {
	mu      sync.Mutex
	waiting map[string]time.Time
	now     func() time.Time
}

// blocked records that the task found eligible agents but none with room on
// its host, and reports whether it has waited long enough to hold the hosts.
func (t *backfillTracker) blocked(taskID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.waiting == nil {
		t.waiting = make(map[string]time.Time)
	}
	now := t.clock()
	since, ok := t.waiting[taskID]
	if !ok {
		t.waiting[taskID] = now
		return false
	}
	return now.Sub(since) >= hostBackfillTimeout
}

// done forgets a task, for example once it was assigned.
func (t *backfillTracker) done(taskID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.waiting, taskID)
}

// prune forgets tasks that are no longer waiting in the queue.
func (t *backfillTracker) prune(pending map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.waiting {
		if !pending[id] {
			delete(t.waiting, id)
		}
	}
}

func (t *backfillTracker) clock() time.Time {
	if t.now != nil {
		return t.now()
	}
	return time.Now()
}
