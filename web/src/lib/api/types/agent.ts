import type { PipelineStatus } from './pipeline';

// AgentWorkflow is a historic workflow processed by an agent, enriched with the
// owning pipeline's repo and number for deep-linking.
export interface AgentWorkflow {
  id: number;
  pipeline_id: number;
  pid: number;
  name: string;
  pipeline_name: string;
  state: PipelineStatus;
  started?: number;
  finished?: number;
  agent_id?: number;
  agent_name?: string;
  error?: string;
  repo_id: number;
  pipeline_number: number;
}

export interface Agent {
  /** Creator opted this disposable worker into permanent retirement. */
  retire_on_exit?: boolean;
  /** Workflows the server hands this record over its lifetime, 0 for no limit. */
  max_lifetime_workflows?: number;
  /** Workflows handed out against max_lifetime_workflows. */
  workflows_claimed?: number;
  /** Terminal state: this record cannot register or receive work again. */
  retired?: boolean;
  id: number;
  name: string;
  owner_id: number;
  org_ids?: number[];
  /** names of the organizations in org_ids, only for users who may read all agents */
  orgs?: AgentOrg[];
  created: number;
  updated: number;
  last_contact: number;
  workflow_polling_healthy: boolean;
  platform: string;
  backend: string;
  capacity: number;
  version: string;
  build_date: string;
  no_schedule: boolean;
  priority: number;
  custom_labels: Record<string, string>;
  limit_mem: number;
  limit_cpu_quota: number;
  /** logical cores of the machine running the workloads, 0 when unknown */
  host_cpus: number;
  /** total memory in bytes of the machine running the workloads, 0 when unknown */
  host_mem: number;
  /** model name of the CPU of the machine running the workloads, empty when unknown */
  host_cpu_model: string;
  /** id from the host file of the machine running the workloads, empty when it defines no budget */
  host_group: string;
  /** memory budget in bytes of the host group, 0 when unlimited */
  host_budget_mem: number;
  /** CPU budget of the host group in milli CPUs, overcommit included, 0 when unlimited */
  host_budget_milli_cpus: number;
  /** memory in bytes one workflow of this agent reserves from the host budget */
  workflow_mem: number;
  /** milli CPUs one workflow of this agent reserves from the host budget */
  workflow_milli_cpus: number;
  /** agent protocol version reported on registration, 0 when unknown */
  protocol_version: number;
  /**
   * how the agent reacts to a restart request: "restart", "off", or "default" to follow the
   * server's CROW_AGENT_REMOTE_UPDATE_DEFAULT; empty for older agents that ignore them
   */
  remote_update: string;
  /** an admin asked the agent to restart once its running workflows finish */
  restart_requested: boolean;
  /** a restart waits for a free slot under the server's parallel restart limit */
  restart_queued: boolean;
  running_workflows: number;
  /** machine id of the host running the workloads, empty when unknown */
  host_machine: string;
  /** hostname of the host running the workloads as the agent's backend sees it, empty when unknown */
  host_machine_name: string;
  /** what the other agents on the host run according to the host's usage ledger, including agents of other servers */
  host_usage?: { instance: string; workflows: number; mem: number; milli_cpus: number }[];
  /**
   * "host_file_not_visible" when the agent's machine has a host group the agent does not see, so it gets no work;
   * "not_reported" when the agent is too old to share a host budget while host groups are in use
   */
  host_capacity_warning?: 'host_file_not_visible' | 'not_reported';
  /** budget of the agent's host group and how much of it is in use, absent when the agent is in none */
  host?: HostSummary;
}

// AgentOrg names an organization an agent is scoped to.
export interface AgentOrg {
  id: number;
  name: string;
  /** the organization is a user's personal namespace */
  is_user: boolean;
}

// HostSummary is the budget of a host group and what the workflows running on
// the host reserve from it, including those of other Crow servers' agents.
export interface HostSummary {
  /** opaque id of the host group */
  id: string;
  /** id from the host file, or the hostname the agents share when it sets none; empty when unknown */
  name: string;
  /** memory budget in bytes, 0 when unlimited */
  budget_mem: number;
  /** CPU budget in milli CPUs, 0 when unlimited */
  budget_milli_cpus: number;
  used_mem: number;
  used_milli_cpus: number;
  /** workflows running on the host */
  workflows: number;
  /** agents of this server in the host group */
  agents: number;
}

// AgentHost is a host group with the agents listed in it.
export interface AgentHost extends HostSummary {
  /** agents matching the filters; `agents` counts all agents in the group */
  members: Agent[];
}

// AgentHosts lists agents grouped by the host budget they share.
export interface AgentHosts {
  hosts: AgentHost[];
  /** agents in no host group */
  unshared: Agent[];
}

// AgentWithToken is only returned when an agent is created; no other endpoint exposes the token.
export interface AgentWithToken extends Agent {
  token: string;
}
