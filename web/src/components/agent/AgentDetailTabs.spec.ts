import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';

import AgentDetailTabs from './AgentDetailTabs.vue';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

async function mountTabs(props: { active: 'info' | 'tasks' | 'logs'; tasksCount?: number }) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/agents/:id', component: { template: '<div />' } }],
  });
  await router.push('/agents/1');
  const wrapper = mount(AgentDetailTabs, { props, global: { plugins: [router], stubs: { RouterLink: false } } });
  await flushPromises();
  return { router, wrapper };
}

describe('agentDetailTabs', () => {
  it('marks only the active tab, although all of them are on one route', async () => {
    const { wrapper } = await mountTabs({ active: 'tasks' });
    const current = wrapper.findAll('[aria-current="page"]');
    expect(current).toHaveLength(1);
    expect(current[0].attributes('data-testid')).toBe('agent-tab-tasks');
  });

  it('keeps the tab in the query and leaves the default tab out of the URL', async () => {
    const { router, wrapper } = await mountTabs({ active: 'info' });
    expect(wrapper.get('[data-testid="agent-tab-logs"]').attributes('href')).toBe('/agents/1?tab=logs');
    await wrapper.get('[data-testid="agent-tab-logs"]').trigger('click');
    await flushPromises();
    expect(router.currentRoute.value.query.tab).toBe('logs');
    expect(wrapper.get('[data-testid="agent-tab-info"]').attributes('href')).toBe('/agents/1');
  });

  it('shows the tasks count only when there are tasks', async () => {
    const busy = await mountTabs({ active: 'info', tasksCount: 3 });
    expect(busy.wrapper.get('[data-testid="agent-tab-tasks"]').text()).toContain('3');
    const idle = await mountTabs({ active: 'info', tasksCount: 0 });
    expect(idle.wrapper.get('[data-testid="agent-tab-tasks"]').text()).toBe('admin.settings.agents.tab_tasks');
  });
});
