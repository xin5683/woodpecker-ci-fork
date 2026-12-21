import { flushPromises, shallowMount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import UserMetrics from './UserMetrics.vue';

const getMetrics = vi.fn();
const queryMetrics = vi.fn();
let mockUser: { admin: boolean; permissions: string[] } = { admin: false, permissions: [] };

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getActiveRepos: vi.fn().mockResolvedValue([]), getMetrics, queryMetrics }),
}));

vi.mock('~/compositions/useAuthentication', () => ({
  default: () => ({ user: mockUser }),
}));

vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: () => {} }));

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {} }),
  useRouter: () => ({ replace: vi.fn() }),
}));

async function mountMetrics() {
  const wrapper = shallowMount(UserMetrics, {
    // Render the toolbar's view slot, where the instance-wide toggle lives.
    global: {
      stubs: {
        Settings: { template: '<div><slot /></div>' },
        ListToolbar: { template: '<div><slot name="filters" /><slot name="view" /></div>' },
      },
    },
  });
  await flushPromises();
  return wrapper;
}

describe('userMetrics instance-wide view', () => {
  beforeEach(() => {
    getMetrics.mockReset().mockResolvedValue({});
    queryMetrics.mockReset().mockResolvedValue({ points: [] });
    // The instance-wide toggle was left on from an earlier visit.
    localStorage.setItem('crow:metrics-show-all', 'true');
  });

  it('shows the toggle and requests all metrics with metrics:all', async () => {
    mockUser = { admin: false, permissions: ['metrics:all'] };
    const wrapper = await mountMetrics();
    expect(wrapper.find('#admin-scope').exists()).toBe(true);
    expect(getMetrics).toHaveBeenCalledWith(expect.objectContaining({ all: true }));
  });

  it('hides the toggle and never requests all metrics without metrics:all', async () => {
    mockUser = { admin: false, permissions: [] };
    const wrapper = await mountMetrics();
    expect(wrapper.find('#admin-scope').exists()).toBe(false);
    expect(getMetrics).not.toHaveBeenCalledWith(expect.objectContaining({ all: true }));
  });
});

describe('userMetrics periods', () => {
  beforeEach(() => {
    localStorage.removeItem('crow:metrics-show-all');
    localStorage.removeItem('crow:metrics-selected-repos');
    localStorage.removeItem('crow:metrics-selected-owners');
    mockUser = { admin: false, permissions: [] };
    getMetrics.mockReset().mockResolvedValue({});
    queryMetrics.mockReset().mockResolvedValue({ points: [] });
  });

  it('loads the last 30 days and the 30 days before them', async () => {
    // Both windows read the clock separately; a second ticking over between
    // the reads would stretch the previous one by a second.
    const now = vi.spyOn(Date, 'now').mockReturnValue(Date.UTC(2026, 10, 12, 8, 0, 0, 999));
    try {
      await mountMetrics();
    } finally {
      now.mockRestore();
    }
    const [[current], [previous]] = getMetrics.mock.calls;
    expect(previous.before).toBe(current.after);
    expect(current.after - previous.after).toBe(30 * 86_400);
  });

  it('asks for the daily pipeline and duration trend of the same period', async () => {
    await mountMetrics();
    const [current] = getMetrics.mock.calls[0];
    expect(queryMetrics).toHaveBeenCalledWith(
      expect.objectContaining({ after: current.after, dimension: 'time', bucket: 'day', metric: 'pipeline_count' }),
    );
    expect(queryMetrics).toHaveBeenCalledWith(expect.objectContaining({ metric: 'avg_build_time' }));
  });

  it('keeps the page when only the trend fails', async () => {
    queryMetrics.mockReset().mockRejectedValue(new Error('nope'));
    const wrapper = await mountMetrics();
    expect(wrapper.findComponent({ name: 'ErrorState' }).exists()).toBe(false);
  });
});

describe('userMetrics loading', () => {
  beforeEach(() => {
    localStorage.removeItem('crow:metrics-show-all');
    mockUser = { admin: false, permissions: [] };
  });

  it('shows the skeleton and reserves the filters from the first render', async () => {
    getMetrics.mockReset().mockReturnValue(new Promise(() => {}));
    const wrapper = shallowMount(UserMetrics, {
      global: {
        stubs: {
          Settings: { template: '<div><slot /></div>' },
          ListToolbar: { template: '<div><slot name="filters" /></div>' },
          Tabs: { template: '<div><slot /></div>' },
        },
      },
    });

    expect(wrapper.find('[role="status"]').exists()).toBe(true);
    expect(wrapper.findAll('[data-testid="metrics-filter-skeleton"]')).toHaveLength(2);
  });
});
