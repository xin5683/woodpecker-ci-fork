import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import type { Autoscaler } from '~/lib/api/types';

import AutoscalerTable from './AutoscalerTable.vue';

const autoscaler = {
  id: 1,
  name: 'fleet',
  enabled: true,
  active_agents: 3,
  max_agents: 8,
  pending_agents: 1,
  pending_since: 1,
  provider: 'hetzner',
  region: 'nbg1',
  instance_type: 'cax31',
  version: '1.4.0',
  last_contact: 0,
} as unknown as Autoscaler;

function mountTable(canWrite = true) {
  return mount(AutoscalerTable, {
    props: { autoscalers: [autoscaler], canWrite, isDeleting: false },
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  });
}

describe('autoscalerTable', () => {
  it('sums up one autoscaler per row', () => {
    const row = mountTable().find('[data-testid="autoscaler-row"]');
    expect(row.text()).toContain('fleet');
    expect(row.text()).toContain('hetzner · nbg1 · cax31');
    expect(row.text()).toContain('1.4.0');
  });

  it('flags agents stuck in provisioning', () => {
    expect(mountTable().text()).toContain('admin.settings.autoscalers.agents.pending_stale');
  });

  it('hides the row actions from users who cannot change autoscalers', () => {
    expect(mountTable(true).find('[data-testid="row-actions"]').exists()).toBe(true);
    expect(mountTable(false).find('[data-testid="row-actions"]').exists()).toBe(false);
  });

  it('sorts from the column headers', async () => {
    const wrapper = mountTable();
    await wrapper.findAll('[data-slot="table-sort-button"]')[0].trigger('click');
    expect(wrapper.emitted('sort')).toEqual([['name']]);
  });

  it('names the state of an autoscaler that never connected', () => {
    expect(mountTable().text()).toContain('admin.settings.autoscalers.status.never');
  });
});
