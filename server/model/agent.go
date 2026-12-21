// Copyright 2021 Woodpecker Authors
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

package model

import (
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tink-crypto/tink-go/v2/subtle/random"
	"github.com/uptrace/bun"

	"codefloe.com/crowci/crow/v7/pipeline"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/pipeline/rpc/proto"
)

type Agent struct {
	bun.BaseModel `bun:"table:agents"`

	ID                     int64               `json:"id"            bun:"id,pk,autoincrement"`
	Created                int64               `json:"created"       bun:",nullzero"`
	Updated                int64               `json:"updated"       bun:",nullzero"`
	Name                   string              `json:"name"          bun:"name"`
	OwnerID                int64               `json:"owner_id"      bun:"owner_id"`
	Token                  string              `json:"-"                         bun:"token"`
	PersistentID           string              `json:"persistent_id"             bun:"persistent_id,type:varchar(64)"`
	LastContact            int64               `json:"last_contact"              bun:"last_contact"`
	WorkflowPollingHealthy bool                `json:"workflow_polling_healthy"  bun:"workflow_polling_healthy"`
	LastWork               int64               `json:"last_work"                 bun:"last_work"`
	Platform               string              `json:"platform"                  bun:"platform,type:varchar(100)"`
	Backend                string              `json:"backend"       bun:"backend,type:varchar(100)"`
	Hostname               string              `json:"hostname"      bun:"hostname,type:varchar(255)"`
	Capacity               int32               `json:"capacity"      bun:"capacity"`
	Version                string              `json:"version"       bun:"version"`
	BuildDate              string              `json:"build_date"    bun:"build_date"`
	NoSchedule             bool                `json:"no_schedule"   bun:"no_schedule"`
	Priority               int32               `json:"priority"      bun:"priority,default:0"`
	CustomLabels           JSONMapStringString `json:"custom_labels"    bun:"custom_labels,type:text"`
	LimitMem               int64               `json:"limit_mem"        bun:"limit_mem"`
	LimitCPUQuota          int64               `json:"limit_cpu_quota"  bun:"limit_cpu_quota"`
	// HostCPUs and HostMem are reported by the agent and describe the machine
	// running the workloads, not the machine running the agent process. They are
	// zero for backends that cannot determine them (e.g. Kubernetes).
	HostCPUs int32 `json:"host_cpus" bun:"host_cpus"`
	HostMem  int64 `json:"host_mem"  bun:"host_mem"`
	// HostCPUModel is the model name of that machine's CPU, empty when the
	// backend cannot determine it.
	HostCPUModel string `json:"host_cpu_model" bun:"host_cpu_model,type:varchar(255)"`
	// ProtocolVersion is the agent protocol version reported on registration.
	// Zero means the agent has not registered since the server started recording it.
	ProtocolVersion int32 `json:"protocol_version" bun:"protocol_version"`
	// RemoteUpdate is how the agent reacts to a restart request: "restart",
	// "off", or "default" to follow the server's CROW_AGENT_REMOTE_UPDATE_DEFAULT.
	// Empty for agents that predate the default and ignore restart requests.
	// Reported by the agent on registration.
	RemoteUpdate string `json:"remote_update" bun:"remote_update,type:varchar(20)"`
	// RestartRequested makes the server stop handing the agent work and ask it
	// to exit once idle. Cleared when the agent registers again. Written only
	// through AgentSetRestartRequested, so a concurrent AgentUpdate from a
	// health report cannot undo a request.
	RestartRequested bool `json:"restart_requested" bun:"restart_requested"`
	// RestartQueued marks the agent for a restart that waits for a free slot
	// under the parallel restart limit. Written only through the restart store
	// methods, like RestartRequested.
	RestartQueued bool `json:"restart_queued" bun:"restart_queued"`
	// AutoRestartVersion is the server release under which the automatic
	// restart policy last asked the agent to restart. The policy asks at most
	// once per server release, so an agent that comes back on the same old
	// release is not restarted in a loop.
	AutoRestartVersion string `json:"-" bun:"auto_restart_version,type:varchar(255)"`
	// OrgIDs scopes the agent to one or more organizations. An empty list means
	// the agent is global and can process tasks from any organization.
	OrgIDs JSONSliceInt64 `json:"org_ids" bun:"org_ids,type:text"`
	// Provisioning is the progress the agent's host reported while it was being
	// set up, oldest first, capped at MaxProvisioningPhases entries.
	Provisioning JSONSliceProvisioningPhase `json:"provisioning,omitempty" bun:"provisioning,type:text"`
	// HostGroup is the id from the host file of the machine running the
	// agent's workloads. All agents reporting the same group on the same
	// machine share the budget below, whoever owns them, so together they
	// cannot overload the host. Empty when the host defines no budget.
	HostGroup string `json:"host_group" bun:"host_group,type:varchar(255)"`
	// HostMachine is the machine id of the host running the agent's
	// workloads, reported even without a host file, so an agent that does not
	// see the file of a host that has one can be held back. Empty when the
	// host has no machine id or the agent predates host capacities.
	HostMachine string `json:"host_machine" bun:"host_machine,type:varchar(255)"`
	// HostMachineName is the hostname of the host running the agent's
	// workloads as its backend sees it, such as the Docker daemon's host
	// rather than the agent's container. Empty when the backend cannot tell.
	HostMachineName string `json:"host_machine_name" bun:"host_machine_name,type:varchar(255)"`
	// HostBudgetMem and HostBudgetMilliCPUs are the host's budget, zero when
	// unlimited. The CPU budget already includes the host's overcommit factor.
	HostBudgetMem       int64 `json:"host_budget_mem"        bun:"host_budget_mem"`
	HostBudgetMilliCPUs int64 `json:"host_budget_milli_cpus" bun:"host_budget_milli_cpus"`
	// WorkflowMem and WorkflowMilliCPUs are what one workflow of this agent
	// reserves from the host budget.
	WorkflowMem       int64 `json:"workflow_mem"        bun:"workflow_mem"`
	WorkflowMilliCPUs int64 `json:"workflow_milli_cpus" bun:"workflow_milli_cpus"`
	// HostInstance is the agent's entry in its host's usage ledger, and
	// HostUsage what the other agents in its host group run according to the
	// ledger, including agents connected to other Crow servers.
	HostInstance string             `json:"-" bun:"host_instance,type:varchar(64)"`
	HostUsage    JSONSliceHostUsage `json:"host_usage,omitempty" bun:"host_usage,type:text"`
	// Retired is terminal and is written only by AgentRetire, so stale health
	// reports and ordinary agent updates cannot make this worker reusable.
	Retired bool `json:"retired"       bun:"retired,notnull,default:false"`
	// RetireOnExit opts a disposable worker into permanent retirement. Only its
	// creator sets this policy; reusable individual tokens keep the default false.
	RetireOnExit bool `json:"retire_on_exit" bun:"retire_on_exit,notnull,default:false"`
	// MaxLifetimeWorkflows is how many workflows the server hands this agent
	// record over its whole lifetime, 0 for no limit. Only its creator sets it,
	// so a token copied out of a running workflow cannot claim more work than
	// the worker it was issued for.
	MaxLifetimeWorkflows int64 `json:"max_lifetime_workflows" bun:"max_lifetime_workflows,notnull,default:0"`
	// WorkflowsClaimed counts the workflows handed out against the budget,
	// including one an open poll has reserved. It is written only by
	// AgentReserveWorkflow and AgentReleaseWorkflow.
	WorkflowsClaimed int64 `json:"workflows_claimed" bun:"workflows_claimed,notnull,default:0"`
} //	@name	Agent

// SetHostCapacity stores the host capacity an agent reported. A nil capacity
// comes from an agent predating host capacities and leaves the fields alone.
func (a *Agent) SetHostCapacity(capacity *rpc.HostCapacity) {
	if capacity == nil {
		return
	}
	// The values come from the agent and are not trusted: a negative
	// reservation would free budget it never held.
	a.HostGroup = capacity.Group
	a.HostMachine = capacity.Machine
	a.HostMachineName = capacity.MachineName
	a.HostInstance = capacity.Instance
	a.HostUsage = make(JSONSliceHostUsage, 0, len(capacity.Usage))
	for _, u := range capacity.Usage {
		a.HostUsage = append(a.HostUsage, rpc.HostUsage{
			Instance:  u.Instance,
			Workflows: max(u.Workflows, 0),
			Mem:       max(u.Mem, 0),
			MilliCPUs: max(u.MilliCPUs, 0),
		})
	}
	a.HostBudgetMem = max(capacity.BudgetMem, 0)
	a.HostBudgetMilliCPUs = max(capacity.BudgetMilliCPUs, 0)
	a.WorkflowMem = max(capacity.WorkflowMem, 0)
	a.WorkflowMilliCPUs = max(capacity.WorkflowMilliCPUs, 0)
}

// HostCapacityFields returns the agent's reported host capacity, to tell
// whether a report changed it with reflect.DeepEqual.
func (a *Agent) HostCapacityFields() rpc.HostCapacity {
	return rpc.HostCapacity{
		Group:             a.HostGroup,
		Machine:           a.HostMachine,
		MachineName:       a.HostMachineName,
		Instance:          a.HostInstance,
		Usage:             slices.Clone([]rpc.HostUsage(a.HostUsage)),
		BudgetMem:         a.HostBudgetMem,
		BudgetMilliCPUs:   a.HostBudgetMilliCPUs,
		WorkflowMem:       a.WorkflowMem,
		WorkflowMilliCPUs: a.WorkflowMilliCPUs,
	}
}

// Host capacity warnings shown with an agent.
const (
	// HostCapacityFileNotVisible marks an agent that reports no host group
	// although its machine has one: it does not see the host file, so it gets
	// no work until it does.
	HostCapacityFileNotVisible = "host_file_not_visible"
	// HostCapacityNotReported marks an agent too old to report host
	// capacities while host groups are in use. It runs unrestricted.
	HostCapacityNotReported = "not_reported"
)

// HostGroups resolves which agents share a host budget.
//
// Host capacities are reported by the agents themselves, so the server only
// lets a report affect agents its owner could affect anyway. Groups reported
// by global agents, which only admins create, span owners: an organization's
// agent on such a machine joins the group and cannot leave it by reporting no
// group, but it cannot change the group's budget either. Groups reported by
// scoped agents only bind agents of the same owner, so an organization cannot
// throttle or hold back another owner's agents by claiming their machine.
// "Owner" here means the agent's owner together with its organizations, see
// trustDomain.
type HostGroups struct {
	// global maps each host group of a global agent to its key, and machines
	// maps each machine with such a group to the key.
	global   map[string]bool
	machines map[string]string
	// owned maps owner and machine to the key of that owner's host group.
	owned map[string]string
}

// NewHostGroups indexes the host groups the agents report.
func NewHostGroups(agents []*Agent) HostGroups {
	g := HostGroups{global: map[string]bool{}, machines: map[string]string{}, owned: map[string]string{}}
	for _, a := range agents {
		if a.HostGroup == "" || !a.IsGlobal() {
			continue
		}
		key := a.hostKey()
		g.global[key] = true
		if a.HostMachine != "" {
			g.machines[a.HostMachine] = key
		}
	}
	for _, a := range agents {
		if a.HostGroup == "" || a.IsGlobal() || a.HostMachine == "" {
			continue
		}
		g.owned[ownerMachine(a)] = g.Key(a)
	}
	return g
}

// Used reports whether any agent shares a host budget.
func (g HostGroups) Used() bool {
	return len(g.global) > 0 || len(g.owned) > 0
}

// hostKey is the host group on the agent's machine. The machine id keeps
// copies of one host file on different machines apart.
func (a *Agent) hostKey() string {
	return a.HostGroup + "@" + a.HostMachine
}

// trustDomain identifies who controls a scoped agent: its owner and the exact
// set of organizations it serves. The owner alone is not enough, since an
// admin can create scoped agents for several organizations that hand the
// tokens to different people.
func (a *Agent) trustDomain() string {
	orgs := slices.Clone([]int64(a.OrgIDs))
	slices.Sort(orgs)
	return fmt.Sprintf("%d%v", a.OwnerID, orgs)
}

func ownerMachine(a *Agent) string {
	return a.trustDomain() + "/" + a.HostMachine
}

// Key returns the key of the host group the agent belongs to, empty when it
// reports none.
func (g HostGroups) Key(a *Agent) string {
	if a.HostGroup == "" {
		return ""
	}
	key := a.hostKey()
	if a.IsGlobal() || g.global[key] {
		return key
	}
	return a.trustDomain() + "/" + key
}

// SetsBudget reports whether the agent's reported budget counts for its
// group. Scoped agents in a group of global agents do not set its budget.
func (g HostGroups) SetsBudget(a *Agent) bool {
	return a.IsGlobal() || !g.global[a.hostKey()]
}

// Missed returns the key of the host group on the agent's machine when the
// agent reports none itself, which means it does not see the host file. Only
// groups of global agents and of the agent's own owner count. Empty otherwise.
func (g HostGroups) Missed(a *Agent) string {
	if a.HostGroup != "" || a.HostMachine == "" {
		return ""
	}
	if key := g.machines[a.HostMachine]; key != "" {
		return key
	}
	if a.IsGlobal() {
		return ""
	}
	return g.owned[ownerMachine(a)]
}

// Warning returns the host capacity warning for the agent, empty when there
// is none.
func (g HostGroups) Warning(a *Agent) string {
	switch {
	case g.Missed(a) != "":
		return HostCapacityFileNotVisible
	case g.Used() && a.LastContact > 0 && proto.AgentProtocol(a.ProtocolVersion) < proto.HostCapacityVersion:
		return HostCapacityNotReported
	default:
		return ""
	}
}

// MaxProvisioningPhases caps how many provisioning phases an agent keeps; the
// oldest are dropped first.
const MaxProvisioningPhases = 20

// ProvisioningPhase is one step a host reported while being set up to run an
// agent, such as installing a hypervisor or building a base image.
type ProvisioningPhase struct {
	Phase string `json:"phase"`
	// Detail is free text from the host, for example the error of a failed
	// phase. It is only returned with the agent, never with workflows.
	Detail string `json:"detail,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	At     int64  `json:"at"`
} //	@name	ProvisioningPhase

// AddProvisioningPhase appends a phase, dropping the oldest beyond
// MaxProvisioningPhases.
func (a *Agent) AddProvisioningPhase(phase ProvisioningPhase) {
	a.Provisioning = append(a.Provisioning, phase)
	if extra := len(a.Provisioning) - MaxProvisioningPhases; extra > 0 {
		a.Provisioning = slices.Clone(a.Provisioning[extra:])
	}
}

// AgentWithStats is used for API responses to include runtime stats.
type AgentWithStats struct {
	Agent
	RunningWorkflows int `json:"running_workflows"`
	// HostCapacityWarning is one of the HostCapacity* warnings, empty when
	// there is nothing to warn about.
	HostCapacityWarning string `json:"host_capacity_warning,omitempty"`
	// Host is the budget of the agent's host group and how much of it is in
	// use, nil when the agent is in none.
	Host *HostSummary `json:"host,omitempty"`
	// Orgs names the organizations in OrgIDs. It is only filled for users who
	// may read all agents, and leaves out organizations that no longer exist.
	Orgs []AgentOrg `json:"orgs,omitempty"`
}

// AgentOrg names an organization an agent is scoped to.
type AgentOrg struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	IsUser bool   `json:"is_user"`
} //	@name	AgentOrg

// HostSummary is the budget of a host group and what the workflows running on
// the host reserve from it, including those of other Crow servers' agents.
type HostSummary struct {
	// ID identifies the host group. It is opaque: the group key contains the
	// machine id, which the API does not hand out.
	ID string `json:"id"`
	// Name is the id from the host file. When the host file sets none, it is
	// the hostname the group's agents share, or empty.
	Name string `json:"name"`
	// BudgetMem and BudgetMilliCPUs are zero when the resource is unlimited.
	BudgetMem       int64 `json:"budget_mem"`
	BudgetMilliCPUs int64 `json:"budget_milli_cpus"`
	UsedMem         int64 `json:"used_mem"`
	UsedMilliCPUs   int64 `json:"used_milli_cpus"`
	// Workflows counts the workflows running on the host.
	Workflows int `json:"workflows"`
	// Agents counts this server's agents in the group.
	Agents int `json:"agents"`
} //	@name	HostSummary

// AgentHost is a host group with the agents in it.
type AgentHost struct {
	HostSummary
	// Members are the agents listed, Agents counts all agents in the group.
	Members []AgentWithStats `json:"members"`
} //	@name	AgentHost

// AgentHosts lists agents grouped by the host budget they share.
type AgentHosts struct {
	Hosts []*AgentHost `json:"hosts"`
	// Unshared are the agents in no host group.
	Unshared []AgentWithStats `json:"unshared"`
} //	@name	AgentHosts

// AgentWithToken is used for API responses that include the token (only on creation).
// Agent.Token is never serialized to JSON, so every other response omits it.
type AgentWithToken struct {
	Agent
	Token string `json:"token"`
} //	@name	AgentWithToken

const (
	IDNotSet = -1
)

// AgentListOptions defines filtering options for listing agents.
type AgentListOptions struct {
	ListOptions
	Search   string // Search in name, platform, backend, custom labels
	Platform string // Filter by platform
	Backend  string // Filter by backend
	Sort     string // Sort field: id, name, platform, backend, last_contact
	Order    string // Sort order: asc or desc
}

// TableName returns the database table name.
func (Agent) TableName() string {
	return "agents"
}

func (a *Agent) IsSystemAgent() bool {
	return a.OwnerID == IDNotSet
}

// IsGlobal reports whether the agent can process tasks from any organization.
// IsReservedAgentLabel reports whether a label key uses the crowci/ prefix that
// the server reserves for its own task metadata and agent scoping. Agents must
// not advertise such labels as custom labels: a custom crowci/org-id would let an
// org-scoped agent claim another org's tasks.
func IsReservedAgentLabel(key string) bool {
	return strings.HasPrefix(key, pipeline.InternalLabelPrefix+"/")
}

// StripReservedAgentLabels returns a copy of labels without reserved keys, and
// the sorted keys that were removed.
func StripReservedAgentLabels(labels map[string]string) (map[string]string, []string) {
	if labels == nil {
		return nil, nil
	}
	kept := make(map[string]string, len(labels))
	var dropped []string
	for k, v := range labels {
		if IsReservedAgentLabel(k) {
			dropped = append(dropped, k)
			continue
		}
		kept[k] = v
	}
	slices.Sort(dropped)
	return kept, dropped
}

func (a *Agent) IsGlobal() bool {
	return len(a.OrgIDs) == 0
}

func GenerateNewAgentToken() string {
	return base32.StdEncoding.EncodeToString(random.GetRandomBytes(32))
}

// GeneratePersistentID creates a stable identity hash for an agent.
// For individual token agents, the token alone provides uniqueness.
// For master token agents, the name (hostname) differentiates agents sharing the same token.
// This hash persists across agent restarts and ID changes, allowing metrics aggregation.
func GeneratePersistentID(token, name, platform, backend string) string {
	// Combine token + name + platform + backend for a stable identity
	// - Token ensures different tokens = different agents
	// - Name (hostname) differentiates master token agents on different hosts
	// - Platform + backend provide additional stability
	data := fmt.Sprintf("%s|%s|%s|%s", token, name, platform, backend)
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

func (a *Agent) GetServerLabels() (map[string]string, error) {
	filters := make(map[string]string)

	// enforce filters for organization-scoped agents; global agents match any org
	if a.IsGlobal() {
		filters[pipeline.LabelOrgID] = "*"
	} else {
		ids := make([]string, len(a.OrgIDs))
		for i, id := range a.OrgIDs {
			ids[i] = strconv.FormatInt(id, 10)
		}
		filters[pipeline.LabelOrgID] = strings.Join(ids, "|")
	}

	return filters, nil
}

func (a *Agent) CanAccessRepo(repo *Repo) bool {
	// global agent
	if a.IsGlobal() {
		return true
	}

	// agent scoped to the repo's organization
	return slices.Contains(a.OrgIDs, repo.OrgID)
}
