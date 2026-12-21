import { flushPromises, mount } from '@vue/test-utils';
import { defineComponent, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import { describe, expect, it, vi } from 'vitest';
import { usePipelineListQuery } from './usePipelineListQuery';

async function setup(url: string) {
  const filters = {
    search: ref(''),
    status: ref(''),
    event: ref<string[]>([]),
    branch: ref(''),
    from: ref(''),
    to: ref(''),
    workflow: ref<string[]>([]),
    cron: ref<string[]>([]),
  };
  const view = defineComponent({
    setup() {
      usePipelineListQuery(filters);
    },
    template: '<div />',
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/repos/:id', name: 'repo', component: view },
      { path: '/repos/:id/pipeline/:number', name: 'repo-pipeline', component: view },
    ],
  });
  await router.push(url);
  const wrapper = mount(view, { global: { plugins: [router] } });
  return { filters, router, wrapper };
}

describe('pipeline list URL state', () => {
  it('restores all filters and preserves unrelated query parameters', async () => {
    const { filters, router, wrapper } = await setup(
      '/repos/1?search=fix&status=failure&event=push&event=manual&branch=feat%2Fa&from=2026-01-01&to=2026-11-05&workflow=test&workflow=build&other=keep',
    );
    expect(Object.fromEntries(Object.entries(filters).map(([key, value]) => [key, value.value]))).toEqual({
      search: 'fix',
      status: 'failure',
      event: ['push', 'manual'],
      branch: 'feat/a',
      from: '2026-01-01',
      to: '2026-11-05',
      workflow: ['test', 'build'],
      cron: [],
    });
    const replace = vi.spyOn(router, 'replace');
    filters.search.value = 'new';
    filters.status.value = '';
    await flushPromises();
    expect(replace).toHaveBeenCalledOnce();
    expect(router.currentRoute.value.query).toMatchObject({ search: 'new', other: 'keep' });
    expect(router.currentRoute.value.query.status).toBeUndefined();
    wrapper.unmount();
  });

  it('restores on back and clears state for a bare shared link', async () => {
    const { filters, router, wrapper } = await setup('/repos/1?status=failure');
    await router.push('/repos/1/pipeline/45');
    await flushPromises();
    expect(filters.status.value).toBe('failure');
    router.back();
    await flushPromises();
    expect(filters.status.value).toBe('failure');
    await router.push('/repos/1');
    await flushPromises();
    expect(filters.status.value).toBe('');
    expect(router.currentRoute.value.fullPath).toBe('/repos/1');
    wrapper.unmount();
  });
});
