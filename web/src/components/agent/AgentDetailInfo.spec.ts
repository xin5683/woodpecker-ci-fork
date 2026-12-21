import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import type { Agent } from '~/lib/api/types';

import AgentDetailInfo from './AgentDetailInfo.vue';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

vi.mock('~/compositions/useDate', () => ({
  useDate: () => ({ timeAgo: () => 'a moment ago' }),
}));

vi.mock('~/compositions/useConfig', () => ({
  default: () => ({ version: '7.0.1', agentProtocol: { version: 21, min_agent: 20 } }),
}));

const baseAgent = {
  id: 7,
  name: 'runner',
  backend: 'docker',
  capacity: 4,
  running_workflows: 3,
  version: '7.0.1',
  protocol_version: 21,
  build_date: '',
  priority: 0,
  last_contact: Math.floor(Date.now() / 1000),
  workflow_polling_healthy: true,
  no_schedule: false,
  custom_labels: {},
  limit_mem: 0,
  limit_cpu_quota: 0,
  host_cpus: 0,
  host_mem: 0,
  host_group: '',
} as unknown as Agent;

function mountInfo(agent: Partial<Agent> = {}) {
  return mount(AgentDetailInfo, {
    props: { agent: { ...baseAgent, ...agent } },
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } },
  });
}

describe('agentDetailInfo', () => {
  it('leads with version, capacity use and last contact', () => {
    const stats = mountInfo().get('[data-testid="agent-stats"]').text();
    expect(stats).toContain('7.0.1');
    expect(stats).toContain('3 / 4');
    expect(stats).toContain('a moment ago');
  });

  it('does not repeat the name, which is the page title', () => {
    const wrapper = mountInfo();
    expect(wrapper.text()).not.toContain('runner');
    expect(wrapper.text()).not.toContain('admin.settings.agents.name.name');
  });

  it('explains an agent that is seen but unhealthy', () => {
    const detail = '[data-testid="agent-health-detail"]';
    expect(mountInfo().find(detail).exists()).toBe(false);
    expect(mountInfo({ workflow_polling_healthy: false }).get(detail).text()).toBe(
      'admin.settings.agents.status.polling_unhealthy',
    );
  });

  it('shows Docker limits only on Docker, host totals and optional facts only when reported', () => {
    const local = mountInfo({ backend: 'local' }).get('[data-testid="agent-facts"]').text();
    expect(local).not.toContain('admin.settings.agents.limit_mem');
    expect(local).not.toContain('admin.settings.agents.host_mem');
    expect(local).not.toContain('admin.settings.agents.priority_label');
    expect(local).not.toContain('admin.settings.agents.build_date');
    expect(local).not.toContain('admin.settings.agents.host_cpu_model');

    const docker = mountInfo({
      host_mem: 1024,
      host_cpus: 8,
      host_cpu_model: 'AMD EPYC 7763 64-Core Processor',
      priority: 2,
      build_date: '2026-10-30',
    })
      .get('[data-testid="agent-facts"]')
      .text();
    expect(docker).toContain('admin.settings.agents.limit_mem');
    expect(docker).toContain('admin.settings.agents.host_mem');
    expect(docker).toContain('admin.settings.agents.priority_label');
    expect(docker).toContain('2026-10-30');
    expect(docker).toContain('AMD EPYC 7763 64-Core Processor');
  });

  it('shows the scope as global or as links to the organizations', () => {
    expect(mountInfo().get('[data-testid="agent-scope"]').text()).toBe('admin.settings.agents.type.global');
    const scope = mountInfo({ org_ids: [2, 3] }).get('[data-testid="agent-scope"]');
    expect(scope.findAll('a').map((link) => link.attributes('href'))).toEqual(['/orgs/2', '/orgs/3']);
    expect(scope.text()).toBe('admin.settings.agents.org_prefix 2admin.settings.agents.org_prefix 3');
  });

  it('names the organizations the server named and marks system agents', () => {
    const scope = mountInfo({
      org_ids: [2, 3],
      orgs: [{ id: 3, name: 'acme', is_user: false }],
    }).get('[data-testid="agent-scope"]');
    expect(scope.findAll('a').map((link) => link.text())).toEqual(['admin.settings.agents.org_prefix 2', 'acme']);
    expect(mountInfo({ owner_id: -1 }).get('[data-testid="agent-scope"]').text()).toBe(
      'admin.settings.agents.type.system',
    );
  });

  it('lists custom labels and says so when there are none', () => {
    expect(
      mountInfo({ custom_labels: { zone: 'nbg1' } })
        .get('[data-testid="agent-labels"]')
        .text(),
    ).toBe('zone=nbg1');
    expect(mountInfo().get('[data-testid="agent-labels"]').text()).toBe('admin.settings.agents.no_custom_labels');
  });

  it('shows the host budget and the capacity warning only when they apply', () => {
    const wrapper = mountInfo();
    expect(wrapper.find('[data-testid="agent-host-budget"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="agent-host-capacity-warning"]').exists()).toBe(false);

    const shared = mountInfo({
      host_group: 'shared-a',
      host_capacity_warning: 'not_reported',
    });
    expect(shared.get('[data-testid="agent-host-budget"]').text()).toContain('shared-a');
    expect(shared.find('[data-testid="agent-host-capacity-warning"]').exists()).toBe(true);
  });
});
