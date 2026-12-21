import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { useTabsProvider } from '~/compositions/useTabs';

import Tab from './Tab.vue';
import Tabs from './Tabs.vue';

vi.stubGlobal(
  'ResizeObserver',
  class {
    observe() {}
    disconnect() {}
  },
);

// The DOM of the tests has no layout, and with no width every tab but one would overflow.
Object.defineProperty(HTMLElement.prototype, 'clientWidth', { configurable: true, value: 1000 });

const router = createRouter({
  history: createMemoryHistory(),
  routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' } }],
});

function mountTabs(showMiddle: { value: boolean }, count: { value: number | undefined }, title: { value: string }) {
  return mount(
    defineComponent({
      setup() {
        useTabsProvider();
        return () =>
          h('div', [
            h(Tabs),
            h(Tab, { to: '/first', title: title.value }),
            showMiddle.value ? h(Tab, { to: '/middle', title: 'Middle' }) : null,
            h(Tab, { to: '/last', title: 'Last', count: count.value }),
          ]);
      },
    }),
    { global: { plugins: [router] } },
  );
}

const titles = (wrapper: ReturnType<typeof mountTabs>) => wrapper.findAll('nav a').map((link) => link.text());

describe('tabs', () => {
  it('puts a tab that appears late at its declared place', async () => {
    const showMiddle = ref(false);
    const wrapper = mountTabs(showMiddle, ref(undefined), ref('First'));
    await flushPromises();
    expect(titles(wrapper)).toEqual(['First', 'Last']);

    showMiddle.value = true;
    await flushPromises();
    expect(titles(wrapper)).toEqual(['First', 'Middle', 'Last']);
  });

  it('removes a tab that goes away', async () => {
    const showMiddle = ref(true);
    const wrapper = mountTabs(showMiddle, ref(undefined), ref('First'));
    await flushPromises();

    showMiddle.value = false;
    await flushPromises();
    expect(titles(wrapper)).toEqual(['First', 'Last']);
  });

  it('follows title and count changes after mount', async () => {
    const count = ref<number | undefined>(undefined);
    const title = ref('First');
    const wrapper = mountTabs(ref(false), count, title);
    await flushPromises();

    title.value = 'Renamed';
    count.value = 3;
    await flushPromises();
    expect(titles(wrapper)).toEqual(['Renamed', 'Last 3']);
  });
});
