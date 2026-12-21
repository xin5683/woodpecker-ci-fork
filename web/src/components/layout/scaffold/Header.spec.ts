import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { h } from 'vue';

import Scaffold from './Scaffold.vue';
import Tab from './Tab.vue';

vi.mock('vue-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-router')>()),
  useRoute: () => ({ name: 'repo' }),
}));

function scaffold(props: Record<string, unknown>, slots: Record<string, () => unknown>) {
  return mount(Scaffold, {
    props,
    slots,
    global: {
      mocks: { $t: (key: string) => key },
      stubs: { ScrollArea: { template: '<div><slot /></div>' }, RouterLink: { template: '<a><slot /></a>' } },
    },
  });
}

describe('page header', () => {
  it('keeps the breadcrumb out of the page title', () => {
    const wrapper = scaffold(
      {},
      { breadcrumb: () => h('span', { 'data-testid': 'crumb' }, 'acme'), title: () => 'Settings' },
    );
    expect(wrapper.find('[data-testid="crumb"]').exists()).toBe(true);
    expect(wrapper.find('h1').text()).toBe('Settings');
  });

  it('leaves no tab row behind on a page without a tab', () => {
    const wrapper = scaffold({ enableTabs: true }, { title: () => 'Repo' });
    expect(wrapper.find('nav').exists()).toBe(false);
  });

  it('shows the tab row as soon as the page declares a tab', async () => {
    const wrapper = scaffold(
      { enableTabs: true },
      { title: () => 'Repo', default: () => h(Tab, { to: { name: 'repo' }, title: 'General' }) },
    );
    await wrapper.vm.$nextTick();
    expect(wrapper.find('nav').exists()).toBe(true);
  });
});
