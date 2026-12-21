import type { AgentProtocol } from '~/compositions/useConfig';
import type { Agent, AgentOrg, HostSummary } from '~/lib/api/types';

type Translator = (key: string) => string;

// agentOrgs lists the organizations the agent is scoped to, with an empty
// name for each one the server did not name.
export function agentOrgs(agent: Agent): AgentOrg[] {
  return (agent.org_ids ?? []).map(
    (id) => agent.orgs?.find((org) => org.id === id) ?? { id, name: '', is_user: false },
  );
}

export function formatBytes(bytes: number, t: Translator): string {
  if (bytes === 0) return t('admin.settings.agents.unlimited');
  const k = 1024;
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return `${Math.round((bytes / k ** i) * 100) / 100} ${sizes[i]}`;
}

export function formatCPUQuota(quota: number, t: Translator): string {
  // CPU quota is in microseconds per 100ms period.
  // 100000 = 1 CPU core, 200000 = 2 CPU cores, etc.
  if (quota === 0) return t('admin.settings.agents.unlimited');
  const cores = quota / 100000;
  return cores >= 1 ? `${cores}` : `${quota}µs`;
}

export function formatHostCores(cores: number, t: Translator): string {
  return `${cores} ${t('admin.settings.agents.cores')}`;
}

// formatMilliCPUs renders milli CPUs as cores, e.g. 1500 as `1.5 cores`.
export function formatMilliCPUs(milliCPUs: number, t: Translator): string {
  if (milliCPUs === 0) return t('admin.settings.agents.unlimited');
  return formatHostCores(Math.round(milliCPUs / 10) / 100, t);
}

// formatHostOthers renders what the other agents on the agent's host run,
// e.g. `2 (8 GB)`, from the host's usage ledger.
export function formatHostOthers(agent: Agent, t: Translator): string {
  const usage = agent.host_usage ?? [];
  const workflows = usage.reduce((sum, u) => sum + u.workflows, 0);
  if (workflows === 0) return '0';
  const mem = usage.reduce((sum, u) => sum + u.mem, 0);
  return mem > 0 ? `${workflows} (${formatBytes(mem, t)})` : `${workflows}`;
}

// HostBudgetRow is one limited resource of a host budget, e.g. memory with
// `6 GB / 16 GB` in use, for rendering as a bar.
export interface HostBudgetRow {
  resource: 'mem' | 'cpu';
  usage: string;
  // percent of the budget in use, capped at 100
  percent: number;
  over: boolean;
}

// hostBudgetRows returns the limited resources of a host budget with how much
// of each is in use. Unlimited resources have no row.
export function hostBudgetRows(host: HostSummary, t: Translator): HostBudgetRow[] {
  const rows: HostBudgetRow[] = [];
  if (host.budget_mem > 0) {
    const used = host.used_mem > 0 ? formatBytes(host.used_mem, t) : '0';
    rows.push({
      resource: 'mem',
      usage: `${used} / ${formatBytes(host.budget_mem, t)}`,
      percent: Math.min(100, (host.used_mem / host.budget_mem) * 100),
      over: host.used_mem > host.budget_mem,
    });
  }
  if (host.budget_milli_cpus > 0) {
    rows.push({
      resource: 'cpu',
      usage: `${Math.round(host.used_milli_cpus / 10) / 100} / ${formatMilliCPUs(host.budget_milli_cpus, t)}`,
      percent: Math.min(100, (host.used_milli_cpus / host.budget_milli_cpus) * 100),
      over: host.used_milli_cpus > host.budget_milli_cpus,
    });
  }
  return rows;
}

// formatWorkflowReservation renders what one workflow of the agent reserves
// from its host budget, e.g. `4 GB, 2 cores`, leaving out what it does not
// reserve.
export function formatWorkflowReservation(agent: Agent, t: Translator): string {
  const parts: string[] = [];
  if (agent.workflow_mem > 0) parts.push(formatBytes(agent.workflow_mem, t));
  if (agent.workflow_milli_cpus > 0) parts.push(formatMilliCPUs(agent.workflow_milli_cpus, t));
  return parts.join(', ');
}

// hasAgentResources reports whether there is anything to show in the resource
// section: either a host total reported by the agent, or the Docker limits that
// have always been displayed for the Docker backend.
export function hasAgentResources(agent: Agent): boolean {
  return agent.host_cpus > 0 || agent.host_mem > 0 || agent.backend === 'docker';
}

// formatAgentMemory renders the per-workflow memory limit against the host
// total, e.g. `4 GB / 64 GB`. Either side is dropped when unknown; with neither
// known it falls back to the limit, which renders as "unlimited".
export function formatAgentMemory(agent: Agent, t: Translator): string {
  const host = agent.host_mem > 0 ? formatBytes(agent.host_mem, t) : null;
  if (host === null) {
    return formatBytes(agent.limit_mem, t);
  }
  return agent.limit_mem > 0 ? `${formatBytes(agent.limit_mem, t)} / ${host}` : host;
}

// formatAgentCPU renders the per-workflow CPU quota against the host core
// count, e.g. `2 / 16 cores`. See formatAgentMemory for the fallbacks.
export function formatAgentCPU(agent: Agent, t: Translator): string {
  const host = agent.host_cpus > 0 ? formatHostCores(agent.host_cpus, t) : null;
  if (host === null) {
    return formatCPUQuota(agent.limit_cpu_quota, t);
  }
  return agent.limit_cpu_quota > 0 ? `${formatCPUQuota(agent.limit_cpu_quota, t)} / ${host}` : host;
}

// agentAcceptsRestart reports whether the agent restarts when asked: it opted
// in, or it follows the server default and that default allows restarts.
export function agentAcceptsRestart(agent: Pick<Agent, 'remote_update'>, restartByDefault: boolean): boolean {
  if (agent.remote_update === 'restart') return true;
  return agent.remote_update === 'default' && restartByDefault;
}

export function getAgentDisplayName(agent: Agent): string {
  return agent.name || `Agent ${agent.id}`;
}

const RELEASE_VERSION = /^v?\d+\.\d+\.\d+/;

export function isAgentVersionMismatch(
  agentVersion: string | undefined | null,
  serverVersion: string | undefined | null,
): boolean {
  if (agentVersion == null || agentVersion === '') return false;
  // A development or next build has no release to compare with.
  if (serverVersion == null || !RELEASE_VERSION.test(serverVersion)) return false;
  return agentVersion !== serverVersion;
}

// AgentCompatibility describes how an agent relates to the server it reports to:
// - incompatible: the server rejects the agent until it is updated
// - outdated: the agent works, but features added since its protocol are unavailable
// - release_differs: a different Crow release, but nothing is missing
// - current: same release as the server
export type AgentCompatibility = 'incompatible' | 'outdated' | 'release_differs' | 'current';

export function getAgentCompatibility(
  agent: Pick<Agent, 'version' | 'protocol_version'>,
  serverVersion: string | undefined | null,
  serverProtocol: AgentProtocol | null,
): AgentCompatibility {
  // protocol_version is 0 until the agent registers with a server that records it.
  if (agent.protocol_version > 0 && serverProtocol !== null) {
    if (agent.protocol_version < serverProtocol.min_agent) return 'incompatible';
    if (agent.protocol_version < serverProtocol.version) return 'outdated';
  }
  return isAgentVersionMismatch(agent.version, serverVersion) ? 'release_differs' : 'current';
}

export function getAgentStatusTone(
  agent: Pick<Agent, 'retired' | 'no_schedule' | 'last_contact' | 'workflow_polling_healthy'>,
): 'ok' | 'warn' | 'bad' | 'off' {
  if (agent.retired || agent.no_schedule) return 'off';
  if (!agent.last_contact || !agent.workflow_polling_healthy) return 'bad';
  const secsSince = Date.now() / 1000 - agent.last_contact;
  if (secsSince < 60) return 'ok';
  return secsSince < 300 ? 'warn' : 'bad';
}

export function getAgentStatusTitle(
  agent: Pick<Agent, 'retired' | 'no_schedule' | 'last_contact' | 'workflow_polling_healthy'>,
  t: Translator,
): string {
  if (agent.retired) return t('admin.settings.agents.status.retired');
  if (agent.no_schedule) return t('admin.settings.agents.status.disabled');
  if (!agent.last_contact || agent.last_contact === 0) return t('admin.settings.agents.status.never_connected');
  if (!agent.workflow_polling_healthy) return t('admin.settings.agents.status.polling_unhealthy');
  const secsSince = Date.now() / 1000 - agent.last_contact;
  if (secsSince < 60) return t('admin.settings.agents.status.healthy');
  if (secsSince < 300) return t('admin.settings.agents.status.unstable');
  return t('admin.settings.agents.status.offline');
}
