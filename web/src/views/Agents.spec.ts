import { enableAutoUnmount, flushPromises, shallowMount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick, reactive, ref } from 'vue';

import Agents from './Agents.vue';

const route = reactive<{ name: string; fullPath: string; query: Record<string, string | undefined> }>({
  name: 'agents',
  fullPath: '/agents',
  query: {},
});
const replace = vi.fn();

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ replace, resolve: () => ({ fullPath: '' }) }),
}));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getAgents: vi.fn().mockResolvedValue([]), getAgentHosts: vi.fn().mockResolvedValue(null) }),
}));
vi.mock('~/compositions/useAuthentication', () => ({ default: () => ({ user: { org_id: 1 } }) }));
vi.mock('~/compositions/useConfig', () => ({ default: () => ({}) }));
vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: vi.fn() }));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify: vi.fn() }) }));
vi.mock('~/compositions/usePermissions', () => ({
  default: () => ({ can: () => true, canAny: () => true }),
}));
vi.mock('~/compositions/usePaginate', () => ({
  usePaginationWithPages: () => ({
    page: ref(1),
    goToPage: vi.fn(),
    reload: vi.fn(),
    data: ref([]),
    loading: ref(false),
    error: ref(),
    hasMore: ref(false),
  }),
}));

enableAutoUnmount(afterEach);

function mountAgents() {
  return shallowMount(Agents, {
    global: { mocks: { $t: (key: string) => key }, stubs: { Settings: { template: '<div><slot /></div>' } } },
  });
}

const filters = (wrapper: ReturnType<typeof mountAgents>) =>
  wrapper.findComponent({ name: 'AgentList' }).props('agentFilters') as { search: string };

describe('agents search in the url', () => {
  beforeEach(() => {
    Object.assign(route, { name: 'agents', query: {} });
    replace.mockClear();
  });

  it('starts from the query and follows it', async () => {
    route.query = { search: 'gaia' };
    const wrapper = mountAgents();
    expect(filters(wrapper).search).toBe('gaia');

    route.query = {};
    await nextTick();
    expect(filters(wrapper).search).toBe('');
  });

  it('replaces the history entry and keeps other parameters', async () => {
    route.query = { other: 'keep' };
    const wrapper = mountAgents();

    wrapper.findComponent({ name: 'AgentList' }).vm.$emit('updateFilters', { search: 'gaia' });
    await flushPromises();

    expect(replace).toHaveBeenCalledExactlyOnceWith({ query: { other: 'keep', search: 'gaia' } });
  });

  it('removes the parameter once the search is empty', async () => {
    route.query = { search: 'gaia' };
    const wrapper = mountAgents();

    wrapper.findComponent({ name: 'AgentList' }).vm.$emit('updateFilters', { search: '' });
    await flushPromises();

    expect(replace).toHaveBeenCalledExactlyOnceWith({ query: {} });
  });

  it('ignores the query of the page navigated to', async () => {
    route.query = { search: 'gaia' };
    const wrapper = mountAgents();

    Object.assign(route, { name: 'repos', query: {} });
    await nextTick();

    expect(filters(wrapper).search).toBe('gaia');
  });
});
