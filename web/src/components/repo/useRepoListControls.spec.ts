import { flushPromises, mount } from '@vue/test-utils';
import { defineComponent, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import { describe, expect, it, vi } from 'vitest';
import type { Repo } from '~/lib/api/types';
import { useRepoListControls, useRepoListQuery } from './useRepoListControls';

describe('repository list controls', () => {
  it('uses the dashboard sort preference and filters failures on either list', async () => {
    const dashboard = useRepoListControls();
    dashboard.sortBy.value = 'alphabetical';
    await nextTick();
    const organization = useRepoListControls();
    expect(organization.sortBy.value).toBe('alphabetical');
    const repos = [
      { id: 1, last_pipeline: { status: 'success' } },
      { id: 2, last_pipeline: { status: 'failure' } },
      { id: 3, last_pipeline: { status: 'error' } },
      { id: 4 },
    ] as Repo[];
    expect(organization.filterByStatus(repos)).toEqual(repos);
    organization.onlyFailing.value = true;
    expect(organization.filterByStatus(repos).map((repo) => repo.id)).toEqual([2, 3]);
    dashboard.sortBy.value = 'status';
  });
});

describe('repository list URL state', () => {
  async function setup(url: string) {
    const search = ref('');
    const { onlyFailing } = useRepoListControls();
    const view = defineComponent({
      setup() {
        useRepoListQuery('repos', search, onlyFailing);
      },
      template: '<div />',
    });
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/repos', name: 'repos', component: view }],
    });
    await router.push(url);
    const wrapper = mount(view, { global: { plugins: [router] } });
    return { search, onlyFailing, router, wrapper };
  }

  it('restores search and the failing filter from a reloaded URL', async () => {
    const { search, onlyFailing, wrapper } = await setup('/repos?search=api&failing=true');
    expect(search.value).toBe('api');
    expect(onlyFailing.value).toBe(true);
    wrapper.unmount();
  });

  it('replaces the URL without adding history, and drops cleared values', async () => {
    const { search, onlyFailing, router, wrapper } = await setup('/repos');
    const push = vi.spyOn(router, 'push');
    search.value = 'a';
    onlyFailing.value = true;
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe('/repos?search=a&failing=true');
    search.value = '';
    onlyFailing.value = false;
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe('/repos');
    expect(push).not.toHaveBeenCalled();
    wrapper.unmount();
  });
});
