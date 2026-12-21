import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const getActiveRepos = vi.fn();
const getAvailableRepos = vi.fn();
const getPublicRepos = vi.fn();
const getAllRepos = vi.fn();
const getRepoPermissions = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getActiveRepos, getAvailableRepos, getPublicRepos, getAllRepos, getRepoPermissions }),
}));

// eslint-disable-next-line import/first
import { useRepoStore } from './repos';

function repo(id: number) {
  return { id, owner: 'o', name: `r${id}`, full_name: `o/r${id}` };
}

describe('repo store loadRepos', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
    window.CROW_USER = { id: 1, login: 'joe' } as never;
  });

  it('includes public repos when includePublic is true, deduped with owned', async () => {
    getActiveRepos.mockResolvedValue([repo(1), repo(2)]);
    getPublicRepos.mockResolvedValue([repo(2), repo(3)]); // repo 2 overlaps with owned

    const store = useRepoStore();
    await store.loadRepos(false, true);

    const ids = store.ownedRepos.map((r) => r.id).toSorted((a, b) => a - b);
    expect(ids).toStrictEqual([1, 2, 3]);
    expect(getPublicRepos).toHaveBeenCalledOnce();
  });

  it('does not load public repos when includePublic is false', async () => {
    getActiveRepos.mockResolvedValue([repo(1)]);

    const store = useRepoStore();
    await store.loadRepos(false, false);

    expect(getPublicRepos).not.toHaveBeenCalled();
    expect(store.ownedRepos.map((r) => r.id)).toStrictEqual([1]);
  });
});

describe('repo store loadRepoPermissions', () => {
  const perms = { pull: true, push: true, admin: false, synced: 0 };

  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
    vi.useRealTimers();
  });

  it('shares one lookup between concurrent and later callers', async () => {
    getRepoPermissions.mockResolvedValue(perms);

    const store = useRepoStore();
    const results = await Promise.all([store.loadRepoPermissions(1), store.loadRepoPermissions(1)]);

    expect(results).toStrictEqual([perms, perms]);
    await expect(store.loadRepoPermissions(1)).resolves.toStrictEqual(perms);
    expect(getRepoPermissions).toHaveBeenCalledOnce();
    expect(getRepoPermissions).toHaveBeenCalledWith(1, { silent: true });
  });

  it('looks each repo up separately', async () => {
    getRepoPermissions.mockResolvedValue(perms);

    const store = useRepoStore();
    await store.loadRepoPermissions(1);
    await store.loadRepoPermissions(2);

    expect(getRepoPermissions).toHaveBeenCalledTimes(2);
  });

  it('resolves to null on failure and retries on the next call', async () => {
    getRepoPermissions.mockRejectedValueOnce(new Error('boom')).mockResolvedValueOnce(perms);

    const store = useRepoStore();

    await expect(store.loadRepoPermissions(1)).resolves.toBeNull();
    await expect(store.loadRepoPermissions(1)).resolves.toStrictEqual(perms);
  });

  it('refreshes after the cache expires', async () => {
    vi.useFakeTimers();
    getRepoPermissions.mockResolvedValue(perms);

    const store = useRepoStore();
    await store.loadRepoPermissions(1);
    vi.advanceTimersByTime(5 * 60 * 1000 + 1);
    await store.loadRepoPermissions(1);

    expect(getRepoPermissions).toHaveBeenCalledTimes(2);
    vi.useRealTimers();
  });
});

function forgeRepo(id: number, active: boolean) {
  return { ...repo(id), forge_id: 1, forge_remote_id: `remote-${id}`, active };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((_resolve, _reject) => {
    resolve = _resolve;
    reject = _reject;
  });
  return { promise, resolve, reject };
}

describe('repo store available repos', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
    getAvailableRepos.mockReset();
  });

  it('replaces the list on every load', async () => {
    const store = useRepoStore();
    getAvailableRepos.mockResolvedValueOnce([forgeRepo(1, true)]);
    await store.loadAvailableRepos();

    getAvailableRepos.mockResolvedValueOnce([forgeRepo(1, false), forgeRepo(2, false)]);
    await store.loadAvailableRepos();

    expect(store.availableRepos?.map((r) => [r.id, r.active])).toStrictEqual([
      [1, false],
      [2, false],
    ]);
  });

  it('keeps the current list visible while a refresh is running', async () => {
    const store = useRepoStore();
    getAvailableRepos.mockResolvedValueOnce([forgeRepo(1, true)]);
    await store.loadAvailableRepos();

    const refresh = deferred<unknown[]>();
    getAvailableRepos.mockReturnValueOnce(refresh.promise);
    const loading = store.loadAvailableRepos();

    expect(store.isLoadingAvailableRepos).toBe(true);
    expect(store.availableRepos?.map((r) => r.id)).toStrictEqual([1]);

    refresh.resolve([forgeRepo(1, true), forgeRepo(2, false)]);
    await loading;

    expect(store.isLoadingAvailableRepos).toBe(false);
    expect(store.availableRepos?.map((r) => r.id)).toStrictEqual([1, 2]);
  });

  it('keeps the current list when a refresh fails', async () => {
    const store = useRepoStore();
    getAvailableRepos.mockResolvedValueOnce([forgeRepo(1, true)]);
    await store.loadAvailableRepos();

    getAvailableRepos.mockRejectedValueOnce(new Error('forge down'));

    await expect(store.loadAvailableRepos()).rejects.toThrow('forge down');
    expect(store.availableRepos?.map((r) => r.id)).toStrictEqual([1]);
    expect(store.isLoadingAvailableRepos).toBe(false);
  });

  it('shares one request between overlapping loads', async () => {
    const store = useRepoStore();
    const refresh = deferred<unknown[]>();
    getAvailableRepos.mockReturnValueOnce(refresh.promise);

    const first = store.loadAvailableRepos();
    const second = store.loadAvailableRepos();
    refresh.resolve([]);
    await Promise.all([first, second]);

    expect(getAvailableRepos).toHaveBeenCalledTimes(1);
  });

  it('updates the matching row and the repo cache when a repo is disabled', async () => {
    const store = useRepoStore();
    getAvailableRepos.mockResolvedValueOnce([forgeRepo(1, true), forgeRepo(2, true)]);
    await store.loadAvailableRepos();

    store.setRepoActive(forgeRepo(1, true) as never, false);

    expect(store.availableRepos?.map((r) => r.active)).toStrictEqual([false, true]);
    expect(store.repos.get(1)?.active).toBe(false);
  });

  it('matches rows per forge, not by remote id alone', async () => {
    const store = useRepoStore();
    getAvailableRepos.mockResolvedValueOnce([
      { ...forgeRepo(1, true), forge_id: 1, forge_remote_id: 'same' },
      { ...forgeRepo(2, true), forge_id: 2, forge_remote_id: 'same' },
    ]);
    await store.loadAvailableRepos();

    store.setRepoActive({ ...forgeRepo(2, true), forge_remote_id: 'same', forge_id: 2 } as never, false);

    expect(store.availableRepos?.map((r) => r.active)).toStrictEqual([true, false]);
  });

  it('records the repo id on a row enabled for the first time', async () => {
    const store = useRepoStore();
    getAvailableRepos.mockResolvedValueOnce([{ ...forgeRepo(0, false), forge_remote_id: 'new' }]);
    await store.loadAvailableRepos();

    store.setRepoActive({ ...forgeRepo(7, false), forge_remote_id: 'new' } as never, true);

    expect(store.availableRepos?.[0]).toMatchObject({ id: 7, active: true });
  });

  it('does not let an in-flight refresh undo a newer change', async () => {
    const store = useRepoStore();
    getAvailableRepos.mockResolvedValueOnce([forgeRepo(1, true)]);
    await store.loadAvailableRepos();

    const refresh = deferred<unknown[]>();
    getAvailableRepos.mockReturnValueOnce(refresh.promise);
    const loading = store.loadAvailableRepos();

    store.setRepoActive(forgeRepo(1, true) as never, false);
    // The server answered from before the disable went through.
    refresh.resolve([forgeRepo(1, true)]);
    await loading;

    expect(store.availableRepos?.[0].active).toBe(false);
  });

  it('forgets the list on reset so the next load starts clean', async () => {
    const store = useRepoStore();
    getAvailableRepos.mockResolvedValueOnce([forgeRepo(1, true)]);
    await store.loadAvailableRepos();

    store.resetAvailableRepos();

    expect(store.availableRepos).toBeNull();
  });
});
