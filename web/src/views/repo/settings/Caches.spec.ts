import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import type { RepoCaches } from '~/lib/api/types';

import Caches from './Caches.vue';

import { announce } from '~/lib/announce';
vi.mock('~/lib/announce', () => ({ announce: vi.fn() }));

const getRepoCaches = vi.fn();
const deleteRepoCache = vi.fn();
const deleteRepoCaches = vi.fn();
const deleteRepoArtifacts = vi.fn();
const notify = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getRepoCaches, deleteRepoCache, deleteRepoCaches, deleteRepoArtifacts }),
}));

vi.mock('~/compositions/useInjectProvide', () => ({
  requiredInject: () => ref({ id: 3, full_name: 'owner/repo' }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify }),
}));

vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: () => {} }));

const NOW = 1760000600;

const populated: RepoCaches = {
  enabled: true,
  size: 3 * 1024 * 1024,
  entries: [
    {
      id: 1,
      repo_id: 3,
      scope: 'refs/heads/main',
      key: 'go-abc123',
      size: 2 * 1024 * 1024,
      committed: true,
      created: NOW - 600,
      last_used: NOW - 100,
    },
    {
      id: 2,
      repo_id: 3,
      scope: 'refs/pull/12/head',
      key: 'node-def456',
      size: 1024 * 1024,
      committed: false,
      created: NOW - 50,
      last_used: NOW - 50,
    },
  ],
};

async function mountCaches() {
  const wrapper = mount(Caches, {
    attachTo: document.body,
    // Render the header slot, where the delete-all action lives.
    global: { stubs: { Settings: { template: '<div><slot name="headerActions" /><slot /></div>' } } },
  });
  await flushPromises();
  return wrapper;
}

// AlertDialog content is teleported to the body, so it is looked up there.
function findInBody(selector: string): HTMLElement | null {
  return document.body.querySelector<HTMLElement>(selector);
}

describe('repo settings caches', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(NOW * 1000);
    getRepoCaches.mockReset();
    deleteRepoCache.mockReset().mockResolvedValue(undefined);
    deleteRepoCaches.mockReset().mockResolvedValue(undefined);
    deleteRepoArtifacts.mockReset();
    notify.mockReset();
  });

  afterEach(() => {
    vi.useRealTimers();
    document.body.innerHTML = '';
  });

  it('shows a loading state until the caches are loaded', async () => {
    let resolveCaches: (value: RepoCaches) => void = () => {};
    getRepoCaches.mockReturnValue(
      new Promise<RepoCaches>((resolve) => {
        resolveCaches = resolve;
      }),
    );
    const wrapper = mount(Caches, {
      global: { stubs: { Settings: { template: '<div><slot name="headerActions" /><slot /></div>' } } },
    });
    await flushPromises();
    expect(wrapper.find('[data-testid="caches-loading"]').exists()).toBe(true);

    resolveCaches({ enabled: true, size: 0, entries: [] });
    await flushPromises();
    expect(wrapper.find('[data-testid="caches-loading"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="caches-empty"]').exists()).toBe(true);
  });

  it('explains that caching is disabled on the server', async () => {
    getRepoCaches.mockResolvedValue({ enabled: false, size: 0, entries: [] });
    const wrapper = await mountCaches();
    expect(wrapper.find('[data-testid="caches-disabled"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="delete-all-caches"]').exists()).toBe(false);
  });

  it('treats a null entry list as empty', async () => {
    getRepoCaches.mockResolvedValue({ enabled: true, size: 0, entries: null });
    const wrapper = await mountCaches();
    expect(wrapper.find('[data-testid="caches-empty"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="delete-all-caches"]').exists()).toBe(false);
  });

  it('lists entries with readable scope, size and a pending badge', async () => {
    getRepoCaches.mockResolvedValue(populated);
    const wrapper = await mountCaches();

    const rows = wrapper.findAll('[data-testid="cache-entry"]');
    expect(rows).toHaveLength(2);

    expect(rows[0].text()).toContain('go-abc123');
    expect(rows[0].text()).toContain('main');
    expect(rows[0].text()).not.toContain('refs/heads/');
    expect(rows[0].text()).toContain('2 MB');
    expect(rows[0].text()).not.toContain('repo.settings.caches.pending');

    expect(rows[1].text()).toContain('#12');
    expect(rows[1].text()).toContain('repo.settings.caches.pending');
  });

  it('deletes all caches after confirmation and reloads', async () => {
    getRepoCaches.mockResolvedValueOnce(populated).mockResolvedValueOnce({ enabled: true, size: 0, entries: [] });
    const wrapper = await mountCaches();

    await wrapper.find('[data-testid="delete-all-caches"]').trigger('click');
    await flushPromises();
    expect(deleteRepoCaches).not.toHaveBeenCalled();

    findInBody('[data-testid="confirm-delete-all-caches"]')!.click();
    await flushPromises();

    expect(deleteRepoCaches).toHaveBeenCalledWith(3);
    expect(announce).toHaveBeenCalledWith('repo.settings.caches.notify_text_all_deleted');
    expect(getRepoCaches).toHaveBeenCalledTimes(2);
    expect(wrapper.find('[data-testid="caches-empty"]').exists()).toBe(true);
  });

  it('shows the artifacts of the repository and deletes them all', async () => {
    getRepoCaches
      .mockResolvedValueOnce({
        enabled: true,
        size: 0,
        entries: [],
        artifacts_enabled: true,
        artifact_entries: 2,
        artifact_size: 2048,
      })
      .mockResolvedValueOnce({
        enabled: true,
        size: 0,
        entries: [],
        artifacts_enabled: true,
        artifact_entries: 0,
        artifact_size: 0,
      });
    deleteRepoArtifacts.mockResolvedValue({ removed: 0, freed: 0, artifacts_removed: 2, artifacts_freed: 2048 });
    const wrapper = await mountCaches();

    expect(wrapper.find('[data-testid="caches-empty"]').exists()).toBe(true);
    expect(wrapper.get('[data-testid="repo-artifacts-size"]').text()).toContain('repo.settings.caches.artifacts_size');
    await wrapper.get('[data-testid="delete-all-artifacts"]').trigger('click');
    await flushPromises();
    findInBody('[data-testid="confirm-delete-all-artifacts"]')!.click();
    await flushPromises();

    expect(deleteRepoArtifacts).toHaveBeenCalledWith(3);
    expect(deleteRepoCaches).not.toHaveBeenCalled();
    expect(wrapper.find('[data-testid="repo-artifacts"]').exists()).toBe(false);
  });

  it('hides the artifacts when the server keeps none', async () => {
    getRepoCaches.mockResolvedValue({ ...populated, artifacts_enabled: false });
    const wrapper = await mountCaches();
    expect(wrapper.find('[data-testid="repo-artifacts"]').exists()).toBe(false);
  });
});
