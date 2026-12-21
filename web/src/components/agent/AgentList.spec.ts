import { afterEach, beforeEach, describe, it, expect, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { ref } from 'vue';
import AgentList from './AgentList.vue';
import type { Agent, AgentHosts } from '~/lib/api/types';

// Mock vue-i18n
vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}));

// Mock compositions
vi.mock('~/compositions/useDate', () => ({
  useDate: () => ({
    timeAgo: (_timestamp: number) => 'Never',
  }),
}));

vi.mock('~/compositions/useConfig', () => ({
  default: () => ({
    version: '1.0.0',
    agentProtocol: { version: 21, min_agent: 20 },
  }),
}));

// Mock useTheme - must be mocked before importing components that use it
vi.mock('~/compositions/useTheme', () => ({
  useTheme: () => ({
    theme: ref('light'),
    storeTheme: ref('auto'),
    themeName: ref('crow-ci'),
    currentTheme: ref({ id: 'crow-ci', name: 'Crow CI', light: {}, dark: {} }),
    availableThemes: ref([]),
  }),
}));

const sampleAgent = {
  id: 1,
  name: 'Test Agent',
  owner_id: 1,
  org_ids: [1],
  created: 0,
  updated: 0,
  last_contact: 0,
  workflow_polling_healthy: true,
  platform: 'linux',
  backend: 'docker',
  capacity: 3,
  version: '1.0.0',
  build_date: '2024-01-15',
  no_schedule: false,
  priority: 0,
  custom_labels: { foo: 'bar' },
  limit_mem: 0,
  limit_cpu_quota: 0,
  host_cpus: 0,
  host_mem: 0,
  host_cpu_model: '',
  host_group: '',
  host_machine: '',
  host_machine_name: '',
  host_budget_mem: 0,
  host_budget_milli_cpus: 0,
  workflow_mem: 0,
  workflow_milli_cpus: 0,
  protocol_version: 21,
  remote_update: '',
  restart_requested: false,
  restart_queued: false,
  running_workflows: 2,
};

function mountWithAgent(
  agent: Agent,
  opts: { isAdmin?: boolean; userOrgId?: number; groupByHost?: boolean; hosts?: AgentHosts | null } = {},
) {
  return mount(AgentList, {
    props: {
      agents: [agent],
      groupByHost: opts.groupByHost,
      hosts: opts.hosts,
      isDeleting: false,
      loading: false,
      isAdmin: opts.isAdmin,
      userOrgId: opts.userOrgId,
      agentFilters: {
        search: '',
        platform: '',
        backend: '',
        sort: 'status',
        order: 'asc',
      },
      currentPage: 1,
      hasMore: false,
      isJumpingToLast: false,
    },
  });
}

function hasManagementButtons(wrapper: ReturnType<typeof mountWithAgent>) {
  return wrapper.find('[data-testid="row-actions"]').exists();
}

describe('agentList', () => {
  beforeEach(() => {
    localStorage.setItem('crow:agents-view', 'cards');
  });

  afterEach(() => {
    localStorage.clear();
  });

  it('clears a search from the no-results action', async () => {
    vi.useFakeTimers();
    try {
      const wrapper = mountWithAgent(sampleAgent);
      await wrapper.setProps({ agents: [], agentFilters: { ...wrapper.props('agentFilters'), search: 'missing' } });
      const clear = wrapper.findAll('button').find((button) => button.text() === 'clear_filters');
      expect(clear).toBeDefined();
      await clear!.trigger('click');
      await vi.advanceTimersByTimeAsync(350);
      expect(wrapper.emitted('updateFilters')).toContainEqual([{ search: '' }]);
    } finally {
      vi.useRealTimers();
    }
  });

  it('renders agent metadata and aligns columns', () => {
    const wrapper = mountWithAgent(sampleAgent, { isAdmin: true, userOrgId: 1 });
    // Check agent name
    expect(wrapper.text()).toContain('Test Agent');
    // Check running/capacity (note: there are spaces around the /)
    expect(wrapper.text()).toContain('2 / 3');
    // Check custom label (rendered as "foo:bar" without space due to margin-based spacing)
    expect(wrapper.text()).toContain('foo:bar');
    // Check that the info grid exists
    const infoGrid = wrapper.find('.grid');
    expect(infoGrid.exists()).toBe(true);
  });

  describe('compact table', () => {
    it('is the default view', () => {
      localStorage.clear();

      expect(mountWithAgent(sampleAgent).find('[data-testid="agent-table"]').exists()).toBe(true);
    });

    it('lists the agents as rows and keeps the choice', async () => {
      const wrapper = mountWithAgent(sampleAgent, { isAdmin: true });
      expect(wrapper.find('[data-testid="agent-table"]').exists()).toBe(false);

      await wrapper.findAll('[role="tab"]')[1].trigger('mousedown', { button: 0 });

      const rows = wrapper.findAll('[data-testid="agent-row"]');
      expect(rows).toHaveLength(1);
      expect(rows[0].text()).toContain('Test Agent');
      expect(rows[0].text()).toContain('2 / 3');
      expect(wrapper.find('[data-testid="agent-card"]').exists()).toBe(false);
      expect(mountWithAgent(sampleAgent).find('[data-testid="agent-table"]').exists()).toBe(true);
    });

    it('sorts from the column headers and reverses on the second click', async () => {
      const wrapper = mountWithAgent(sampleAgent, { isAdmin: true });
      await wrapper.findAll('[role="tab"]')[1].trigger('mousedown', { button: 0 });

      await wrapper.findAll('[data-slot="table-sort-button"]')[0].trigger('click');
      expect(wrapper.emitted('updateFilters')?.at(-1)).toEqual([{ sort: 'name', order: 'asc' }]);

      await wrapper.setProps({ agentFilters: { ...wrapper.props('agentFilters'), sort: 'name', order: 'asc' } });
      await wrapper.findAll('[data-slot="table-sort-button"]')[0].trigger('click');
      expect(wrapper.emitted('updateFilters')?.at(-1)).toEqual([{ sort: 'name', order: 'desc' }]);
    });

    it('keeps edit and delete behind the same permission as the card', async () => {
      const wrapper = mountWithAgent(sampleAgent, { isAdmin: false });
      await wrapper.findAll('[role="tab"]')[1].trigger('mousedown', { button: 0 });

      expect(hasManagementButtons(wrapper)).toBe(false);
    });
  });

  describe('host resources', () => {
    it('renders the per-workflow limit against the host total', () => {
      const wrapper = mountWithAgent({
        ...sampleAgent,
        limit_mem: 4 * 1024 ** 3,
        limit_cpu_quota: 200000,
        host_cpus: 16,
        host_mem: 64 * 1024 ** 3,
      });
      expect(wrapper.text()).toContain('4 GB / 64 GB');
      expect(wrapper.text()).toContain('2 / 16 admin.settings.agents.cores');
    });

    it('renders host totals for a backend without limits', () => {
      const wrapper = mountWithAgent({
        ...sampleAgent,
        backend: 'local',
        host_cpus: 8,
        host_mem: 16 * 1024 ** 3,
      });
      expect(wrapper.text()).toContain('16 GB');
      expect(wrapper.text()).toContain('8 admin.settings.agents.cores');
    });

    it('omits the resource section when nothing is known', () => {
      const wrapper = mountWithAgent({ ...sampleAgent, backend: 'kubernetes' });
      expect(wrapper.text()).not.toContain('admin.settings.agents.resource_mem');
    });
  });

  describe('host budget', () => {
    const host = {
      id: 'abc',
      name: 'build-box',
      budget_mem: 16 * 1024 ** 3,
      budget_milli_cpus: 8000,
      used_mem: 6 * 1024 ** 3,
      used_milli_cpus: 3500,
      workflows: 3,
      agents: 2,
    };

    it('shows the host usage instead of the agent resources', () => {
      const wrapper = mountWithAgent({
        ...sampleAgent,
        host_group: 'build-box',
        host_mem: 64 * 1024 ** 3,
        workflow_mem: 2 * 1024 ** 3,
        workflow_milli_cpus: 1000,
        host,
      });
      const cell = wrapper.find('[data-testid="agent-host"]');
      expect(cell.text()).toContain('build-box');
      expect(cell.text()).toContain('6 GB / 16 GB');
      expect(cell.text()).toContain('3.5 / 8 admin.settings.agents.cores');
      expect(cell.findAll('[data-slot="progress"]')).toHaveLength(2);
      expect(wrapper.text()).not.toContain('admin.settings.agents.section_resources');
    });

    it('leaves out unlimited resources', () => {
      const wrapper = mountWithAgent({
        ...sampleAgent,
        host_group: 'build-box',
        host: { ...host, budget_milli_cpus: 0 },
      });
      expect(wrapper.find('[data-testid="agent-host"]').findAll('[data-slot="progress"]')).toHaveLength(1);
    });

    it('marks a budget in use beyond its limit', () => {
      const wrapper = mountWithAgent({
        ...sampleAgent,
        host_group: 'build-box',
        host: { ...host, used_mem: 20 * 1024 ** 3 },
      });
      expect(wrapper.find('[data-testid="agent-host"] .text-destructive').text()).toBe('20 GB / 16 GB');
    });

    it('warns about an agent that does not see the host file', () => {
      const wrapper = mountWithAgent({
        ...sampleAgent,
        host_capacity_warning: 'host_file_not_visible' as const,
        host,
      });
      expect(wrapper.find('[data-testid="agent-host-warning"]').text()).toBe(
        'admin.settings.agents.host_capacity_warning.host_file_not_visible.title',
      );
    });
  });

  describe('group by host', () => {
    beforeEach(() => {
      localStorage.clear();
    });

    const summary = {
      id: 'abc',
      name: 'build-box',
      budget_mem: 16 * 1024 ** 3,
      budget_milli_cpus: 0,
      used_mem: 4 * 1024 ** 3,
      used_milli_cpus: 0,
      workflows: 2,
      agents: 2,
    };
    const grouped = { ...sampleAgent, host_group: 'build-box', host: summary };
    const hosts: AgentHosts = {
      hosts: [
        {
          ...summary,
          members: [grouped, { ...grouped, id: 2, name: 'Second Agent', platform: 'windows', running_workflows: 1 }],
        },
      ],
      unshared: [{ ...sampleAgent, id: 3, name: 'Lonely Agent' }],
    };

    it('hides the toggle until an agent shares a host', () => {
      expect(mountWithAgent(sampleAgent).find('[data-testid="agent-group-by-host"]').exists()).toBe(false);
      expect(mountWithAgent(grouped).find('[data-testid="agent-group-by-host"]').exists()).toBe(true);
    });

    it('asks to turn grouping on', async () => {
      const wrapper = mountWithAgent(grouped);
      await wrapper.find('[data-testid="agent-group-by-host"]').trigger('click');
      expect(wrapper.emitted('update:groupByHost')).toEqual([[true]]);
    });

    it('lists the hosts folded with their usage', () => {
      const wrapper = mountWithAgent(grouped, { groupByHost: true, hosts });
      const group = wrapper.find('[data-testid="agent-host-group"]');
      expect(group.text()).toContain('build-box');
      expect(group.text()).toContain('4 GB / 16 GB');
      expect(group.text()).toContain('3 / 6');
      expect(group.find('[data-testid="agent-host-members"]').text()).toContain('Second Agent');
      expect(group.findAll('[data-testid="agent-card"]')).toHaveLength(0);
      expect(wrapper.find('[data-testid="agent-unshared"]').text()).toContain('Lonely Agent');
      expect(wrapper.find('nav').exists()).toBe(false);
    });

    it('unfolds a host and remembers it', async () => {
      const wrapper = mountWithAgent(grouped, { groupByHost: true, hosts });
      await wrapper.find('[data-testid="agent-host-toggle"]').trigger('click');
      await flushPromises();
      const group = wrapper.find('[data-testid="agent-host-group"]');
      expect(group.findAll('[data-testid="agent-card"]')).toHaveLength(2);
      expect(group.findAll('[data-testid="agent-host"] [data-slot="progress"]')).toHaveLength(0);
      expect(group.find('[data-testid="agent-host-members"]').exists()).toBe(false);
      expect(JSON.parse(localStorage.getItem('crow-agents-open-hosts') ?? '[]')).toEqual(['abc']);
    });

    it('unfolds the hosts while filtering and drops those with no agent left', async () => {
      const wrapper = mountWithAgent(grouped, { groupByHost: true, hosts });
      const vm = wrapper.vm as unknown as { togglePlatform: (value: string, checked: boolean) => void };
      vm.togglePlatform('windows', true);
      await flushPromises();
      expect(wrapper.findAll('[data-testid="agent-host-group"] [data-testid="agent-card"]')).toHaveLength(1);
      expect(wrapper.find('[data-testid="agent-unshared"]').exists()).toBe(false);
    });

    it('marks a host without a name as unnamed', () => {
      const unnamed = { ...hosts, hosts: [{ ...hosts.hosts[0], name: '' }] };
      const toggle = mountWithAgent(grouped, { groupByHost: true, hosts: unnamed }).find(
        '[data-testid="agent-host-toggle"]',
      );
      expect(toggle.text()).toContain('admin.settings.agents.host_unnamed');
      expect(toggle.find('.font-mono').exists()).toBe(false);
    });

    it('shows placeholders while the hosts load', () => {
      const wrapper = mountWithAgent(grouped, { groupByHost: true, hosts: null });
      expect(wrapper.find('[data-testid="agent-card"]').exists()).toBe(false);
    });
  });

  describe('version compatibility', () => {
    function compatibility(wrapper: ReturnType<typeof mountWithAgent>) {
      return wrapper.find('[data-testid="agent-compatibility"]');
    }

    it('shows nothing for an agent on the server release', () => {
      expect(compatibility(mountWithAgent(sampleAgent)).exists()).toBe(false);
    });

    it('flags an agent on an older protocol as outdated', () => {
      const icon = compatibility(mountWithAgent({ ...sampleAgent, version: '0.9.0', protocol_version: 20 }));
      expect(icon.attributes('data-compatibility')).toBe('outdated');
      expect(icon.attributes('title')).toBe('admin.settings.agents.version.outdated');
    });

    it('flags an agent below the server minimum as incompatible', () => {
      const icon = compatibility(mountWithAgent({ ...sampleAgent, version: '0.8.0', protocol_version: 19 }));
      expect(icon.attributes('data-compatibility')).toBe('incompatible');
    });

    it('shows a pending restart', () => {
      expect(mountWithAgent(sampleAgent).find('[data-testid="agent-restart-pending"]').exists()).toBe(false);
      const wrapper = mountWithAgent({ ...sampleAgent, restart_requested: true });
      expect(wrapper.find('[data-testid="agent-restart-pending"]').exists()).toBe(true);
    });

    it('shows a queued restart', () => {
      expect(mountWithAgent(sampleAgent).find('[data-testid="agent-restart-queued"]').exists()).toBe(false);
      const wrapper = mountWithAgent({ ...sampleAgent, restart_queued: true });
      expect(wrapper.find('[data-testid="agent-restart-queued"]').exists()).toBe(true);
    });

    it('marks a different release on the same protocol as informational', () => {
      const icon = compatibility(mountWithAgent({ ...sampleAgent, version: '1.0.1' }));
      expect(icon.attributes('data-compatibility')).toBe('release_differs');
    });
  });

  describe('management button visibility', () => {
    it('shows edit/delete buttons for admin on a global agent', () => {
      const wrapper = mountWithAgent({ ...sampleAgent, org_ids: [] }, { isAdmin: true });
      expect(hasManagementButtons(wrapper)).toBe(true);
    });

    it('shows edit/delete buttons for admin on a user/org agent in another org', () => {
      const wrapper = mountWithAgent({ ...sampleAgent, org_ids: [42] }, { isAdmin: true, userOrgId: 1 });
      expect(hasManagementButtons(wrapper)).toBe(true);
    });

    it('shows edit/delete buttons for a regular user on their own org agent', () => {
      const wrapper = mountWithAgent({ ...sampleAgent, org_ids: [1] }, { isAdmin: false, userOrgId: 1 });
      expect(hasManagementButtons(wrapper)).toBe(true);
    });

    it('hides edit/delete buttons for a regular user on a global agent', () => {
      const wrapper = mountWithAgent({ ...sampleAgent, org_ids: [] }, { isAdmin: false, userOrgId: 1 });
      expect(hasManagementButtons(wrapper)).toBe(false);
    });

    it("hides edit/delete buttons for a regular user on another org's agent", () => {
      const wrapper = mountWithAgent({ ...sampleAgent, org_ids: [42] }, { isAdmin: false, userOrgId: 1 });
      expect(hasManagementButtons(wrapper)).toBe(false);
    });
  });

  describe('instance roles', () => {
    // Agents.vue passes is-admin = can('agents:write'), which an auditor lacks and an operator holds.
    it('hides edit/delete buttons for an auditor on agents outside their org', () => {
      const global = mountWithAgent({ ...sampleAgent, org_ids: [] }, { isAdmin: false, userOrgId: 1 });
      const otherOrg = mountWithAgent({ ...sampleAgent, org_ids: [42] }, { isAdmin: false, userOrgId: 1 });
      expect(hasManagementButtons(global)).toBe(false);
      expect(hasManagementButtons(otherOrg)).toBe(false);
    });

    it('shows edit/delete buttons for an operator on every agent', () => {
      const global = mountWithAgent({ ...sampleAgent, org_ids: [] }, { isAdmin: true, userOrgId: 1 });
      const otherOrg = mountWithAgent({ ...sampleAgent, org_ids: [42] }, { isAdmin: true, userOrgId: 1 });
      expect(hasManagementButtons(global)).toBe(true);
      expect(hasManagementButtons(otherOrg)).toBe(true);
    });
  });

  describe('missing org_ids', () => {
    // Servers predating the empty-array normalization send org_ids: null for
    // global agents, which used to throw on `.length` and blank the whole list.
    const agentWithoutOrgIDs = { ...sampleAgent, org_ids: null as unknown as number[] };

    it('renders a global agent whose org_ids is null', () => {
      const wrapper = mountWithAgent(agentWithoutOrgIDs, { isAdmin: true, userOrgId: 1 });
      expect(wrapper.text()).toContain('Test Agent');
      expect(wrapper.text()).toContain('admin.settings.agents.type.global');
    });

    it('hides edit/delete buttons for a regular user when org_ids is null', () => {
      const wrapper = mountWithAgent(agentWithoutOrgIDs, { isAdmin: false, userOrgId: 1 });
      expect(hasManagementButtons(wrapper)).toBe(false);
    });
  });
});
