import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushPromises } from '@vue/test-utils';
import { nextTick, ref } from 'vue';
import { usePipelineStore } from '~/store/pipelines';
import useReactivePipelines from './useReactivePipelines';

// Stubbed to keep the toast component (and its theme/localStorage access at
// import time) out of this test's module graph.
vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify: vi.fn() }),
}));

describe('useReactivePipelines filter query params', () => {
  let requestedUrls: string[];

  beforeEach(() => {
    setActivePinia(createPinia());
    requestedUrls = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        requestedUrls.push(url);
        return {
          ok: true,
          status: 200,
          headers: new Headers({ 'Content-Type': 'application/json' }),
          json: async () => [],
        };
      }),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function lastQuery() {
    return new URL(requestedUrls.at(-1)!, 'http://localhost').searchParams;
  }

  // The server declares this filter as `event` (GetPipelinesInput in
  // server/api/pipeline.go) and huma silently ignores unknown query params, so
  // sending `events` turned the whole event filter into a no-op.
  it('sends selected events as the `event` param', async () => {
    useReactivePipelines({
      repoId: ref(3),
      filters: { events: ref(['push', 'pull_request']) },
    });
    await vi.waitFor(() => expect(requestedUrls).toHaveLength(1));

    expect(lastQuery().get('event')).toBe('push,pull_request');
    expect(lastQuery().has('events')).toBe(false);
  });

  it('sends one status and resets pagination when it changes or clears', async () => {
    const status = ref('failure');
    const list = useReactivePipelines({ repoId: ref(3), filters: { status } });
    await vi.waitFor(() => expect(list.loading.value).toBe(false));
    expect(lastQuery().get('status')).toBe('failure');
    status.value = 'running';
    await vi.waitFor(() => expect(requestedUrls).toHaveLength(2));
    expect(lastQuery().get('status')).toBe('running');
    expect(lastQuery().get('page')).toBe('1');
    await vi.waitFor(() => expect(list.loading.value).toBe(false));
    status.value = '';
    await vi.waitFor(() => expect(requestedUrls).toHaveLength(3));
    expect(lastQuery().has('status')).toBe(false);
  });

  it('omits the event param when nothing is selected', async () => {
    useReactivePipelines({ repoId: ref(3), filters: { events: ref([]) } });
    await vi.waitFor(() => expect(requestedUrls).toHaveLength(1));

    expect(lastQuery().has('event')).toBe(false);
  });

  it('replaces a window fetched for other filters when a list mounts after they changed', async () => {
    const status = ref('failure');
    const first = useReactivePipelines({ repoId: ref(3), filters: { status } });
    await vi.waitFor(() => expect(first.loading.value).toBe(false));
    await vi.waitFor(() => expect(usePipelineStore().getPaginationState(3)?.hasMore).toBe(false));

    const second = useReactivePipelines({ repoId: ref(3), filters: { status: ref('') } });
    await vi.waitFor(() => expect(requestedUrls).toHaveLength(2));
    await vi.waitFor(() => expect(second.loading.value).toBe(false));

    expect(lastQuery().has('status')).toBe(false);
    expect(lastQuery().get('page')).toBe('1');
  });

  it('continues the window when a list mounts with the filters it was fetched for', async () => {
    const status = ref('failure');
    const first = useReactivePipelines({ repoId: ref(3), filters: { status } });
    await vi.waitFor(() => expect(first.loading.value).toBe(false));
    usePipelineStore().updatePagination(3, { hasMore: true });

    useReactivePipelines({ repoId: ref(3), filters: { status: ref('failure') } });
    await vi.waitFor(() => expect(requestedUrls).toHaveLength(2));

    expect(lastQuery().get('page')).toBe('2');
  });

  it('does not reload when a filter is replaced by an equal value', async () => {
    const events = ref(['push']);
    const list = useReactivePipelines({ repoId: ref(3), filters: { events } });
    await vi.waitFor(() => expect(list.loading.value).toBe(false));
    events.value = ['push'];
    await nextTick();
    expect(requestedUrls).toHaveLength(1);
  });

  it('lets a filter change win over the page and filters still in flight', async () => {
    const pending = new Map<string, (rows: { id: number; number: number; created: number }[]) => void>();
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const key = new URL(url, 'http://localhost').searchParams.get('status') ?? 'all';
        requestedUrls.push(url);
        const rows = await new Promise<unknown>((resolve) => pending.set(key, resolve));
        return {
          ok: true,
          status: 200,
          headers: new Headers({ 'Content-Type': 'application/json' }),
          json: async () => rows,
        };
      }),
    );
    const status = ref('failure');
    const list = useReactivePipelines({ repoId: ref(3), filters: { status } });
    await vi.waitFor(() => expect(pending.has('failure')).toBe(true));

    status.value = 'running';
    await vi.waitFor(() => expect(pending.has('running')).toBe(true));
    status.value = '';
    await vi.waitFor(() => expect(pending.has('all')).toBe(true));

    pending.get('all')!([{ id: 1, number: 1, created: 1 }]);
    await vi.waitFor(() => expect(list.loading.value).toBe(false));
    pending.get('running')!([{ id: 2, number: 2, created: 2 }]);
    pending.get('failure')!([{ id: 3, number: 3, created: 3 }]);
    await flushPromises();

    expect(list.pipelines.value.map((pipeline) => pipeline.number)).toEqual([1]);
    expect(list.loading.value).toBe(false);
  });

  it('reloads the current repository with its filters after recovery', async () => {
    const list = useReactivePipelines({
      repoId: ref(3),
      filters: { events: ref(['push']), branch: ref('main') },
    });
    await vi.waitFor(() => expect(list.loading.value).toBe(false));

    usePipelineStore().markSseReconnect();
    await vi.waitFor(() => expect(requestedUrls).toHaveLength(2));

    expect(lastQuery().get('event')).toBe('push');
    expect(lastQuery().get('branch')).toBe('main');
    expect(lastQuery().get('page')).toBe('1');
  });
});
