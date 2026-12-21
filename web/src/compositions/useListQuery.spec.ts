import { flushPromises, mount } from '@vue/test-utils';
import { defineComponent, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import { describe, expect, it, vi } from 'vitest';
import { useListQuery } from './useListQuery';

async function setup(url: string) {
  const search = ref('');
  const view = defineComponent({
    setup() {
      useListQuery('secrets', { search });
    },
    template: '<div />',
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/secrets', name: 'secrets', component: view },
      { path: '/other', name: 'other', component: view },
    ],
  });
  await router.push(url);
  const wrapper = mount(view, { global: { plugins: [router] } });
  return { search, router, wrapper };
}

describe('list URL state', () => {
  it('remembers the query of the list after leaving it, for links back', async () => {
    let lastQuery: ReturnType<typeof useListQuery> | undefined;
    const search = ref('');
    const view = defineComponent({
      setup() {
        lastQuery = useListQuery('secrets', { search });
      },
      template: '<div />',
    });
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/secrets', name: 'secrets', component: view },
        { path: '/other', name: 'other', component: view },
      ],
    });
    await router.push('/secrets?search=token&tab=ignored');
    const wrapper = mount(view, { global: { plugins: [router] } });
    await router.push('/other');
    await flushPromises();
    expect(lastQuery?.value).toEqual({ search: 'token' });
    wrapper.unmount();
  });

  it('restores from the URL and follows later navigation', async () => {
    const { search, router, wrapper } = await setup('/secrets?search=token');
    expect(search.value).toBe('token');
    await router.push('/secrets');
    await flushPromises();
    expect(search.value).toBe('');
    wrapper.unmount();
  });

  it('writes with replace and leaves other routes alone', async () => {
    const { search, router, wrapper } = await setup('/secrets?tab=keep');
    const replace = vi.spyOn(router, 'replace');
    search.value = 'to';
    await flushPromises();
    expect(replace).toHaveBeenCalledOnce();
    expect(router.currentRoute.value.query).toEqual({ tab: 'keep', search: 'to' });
    await router.push('/other?search=elsewhere');
    await flushPromises();
    expect(search.value).toBe('to');
    search.value = 'token';
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ search: 'elsewhere' });
    wrapper.unmount();
  });
});
