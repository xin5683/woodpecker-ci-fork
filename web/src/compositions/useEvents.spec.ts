import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import useEvents from './useEvents';

const mocks = vi.hoisted(() => ({
  on: vi.fn(),
  load: vi.fn().mockResolvedValue(undefined),
  markSseReconnect: vi.fn(),
  setSseLost: vi.fn(),
  auth: { isAuthenticated: true, isSessionExpired: false },
  refreshWatches: Object.assign(vi.fn(), { cancel: vi.fn() }),
  watchItems: { value: [] as { watch: { repo_id: number; event: string; target: string } }[] },
}));
vi.mock('./useApiClient', () => ({ default: () => ({ on: mocks.on }) }));
vi.mock('~/store/auth', () => ({ useAuthStore: () => mocks.auth }));
vi.mock('~/store/repos', () => ({ useRepoStore: () => ({ setRepo: vi.fn() }) }));
vi.mock('~/store/pipelines', () => ({
  usePipelineStore: () => ({
    markSseReconnect: mocks.markSseReconnect,
    setSseLost: mocks.setSseLost,
    setPipeline: vi.fn(),
    markAsSSEDelivered: vi.fn(),
  }),
}));
vi.mock('~/compositions/usePipelineFeed', () => ({
  default: () => ({ load: mocks.load, loadWorkflowApprovals: vi.fn() }),
}));
vi.mock('~/compositions/useWatches', () => ({
  refreshWatchesDebounced: mocks.refreshWatches,
  useWatches: () => ({ items: mocks.watchItems }),
}));

describe('event stream recovery', () => {
  let cleanup: (() => void) | undefined;
  let streams: (EventTarget & { close: ReturnType<typeof vi.fn>; readyState?: number })[];
  let handlers: ((data: unknown) => void)[];

  function finish(repoId: number, pipeline: Record<string, unknown>) {
    handlers[0]({ repo: { id: repoId }, pipeline: { number: 1, status: 'failure', ...pipeline } });
  }

  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    vi.stubGlobal('EventSource', { CLOSED: 2 });
    mocks.auth.isAuthenticated = true;
    mocks.auth.isSessionExpired = false;
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
    streams = [];
    handlers = [];
    mocks.watchItems.value = [];
    mocks.on.mockImplementation((handler: (data: unknown) => void) => {
      const stream = Object.assign(new EventTarget(), { close: vi.fn() });
      streams.push(stream);
      handlers.push(handler);
      return stream;
    });
    cleanup = useEvents();
  });

  afterEach(() => {
    cleanup?.();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it('refreshes the shared feed and current view on initial connect and reconnect', async () => {
    for (let count = 1; count <= 2; count++) {
      streams[0].dispatchEvent(new Event('open'));
      await vi.advanceTimersByTimeAsync(250);
      expect(mocks.load).toHaveBeenCalledTimes(count);
      expect(mocks.markSseReconnect).toHaveBeenCalledTimes(count);
    }
  });

  it('replaces a stale connection on tab return, coalescing focus and visibility events', async () => {
    document.dispatchEvent(new Event('visibilitychange'));
    window.dispatchEvent(new Event('focus'));
    await vi.advanceTimersByTimeAsync(500);
    expect(streams[0].close).toHaveBeenCalledOnce();
    expect(mocks.on).toHaveBeenCalledTimes(2);
    expect(mocks.load).toHaveBeenCalledOnce();
    streams[1].dispatchEvent(new Event('open'));
    await vi.advanceTimersByTimeAsync(250);
    expect(mocks.load).toHaveBeenCalledTimes(2);
  });

  it.each(['online', 'pageshow'])('recovers after %s', async (event) => {
    window.dispatchEvent(new Event(event));
    await vi.advanceTimersByTimeAsync(500);
    expect(mocks.on).toHaveBeenCalledTimes(2);
    expect(mocks.load).toHaveBeenCalledOnce();
  });

  it('does not reconnect in the background or after session expiration', async () => {
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    document.dispatchEvent(new Event('visibilitychange'));
    await vi.advanceTimersByTimeAsync(500);
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
    mocks.auth.isAuthenticated = false;
    mocks.auth.isSessionExpired = true;
    window.dispatchEvent(new Event('focus'));
    streams[0].dispatchEvent(new Event('open'));
    await vi.advanceTimersByTimeAsync(500);
    expect(mocks.on).toHaveBeenCalledOnce();
    expect(mocks.load).not.toHaveBeenCalled();
  });

  it('removes listeners and pending recovery on cleanup', async () => {
    window.dispatchEvent(new Event('focus'));
    cleanup?.();
    cleanup = undefined;
    window.dispatchEvent(new Event('online'));
    await vi.advanceTimersByTimeAsync(1000);
    expect(mocks.on).toHaveBeenCalledOnce();
    expect(mocks.load).not.toHaveBeenCalled();
    expect(streams[0].close).toHaveBeenCalledOnce();
  });

  it.each([3000, 5000])('stays quiet through a drop that a browser retries after %i ms', async (retry) => {
    streams[0].dispatchEvent(new Event('error'));
    await vi.advanceTimersByTimeAsync(retry);
    streams[0].dispatchEvent(new Event('open'));
    await vi.advanceTimersByTimeAsync(20000);

    expect(mocks.setSseLost).not.toHaveBeenCalledWith(true);
  });

  it('stays quiet while a proxy ends the stream on a schedule', async () => {
    for (let cycle = 0; cycle < 4; cycle++) {
      await vi.advanceTimersByTimeAsync(15000);
      streams[0].dispatchEvent(new Event('error'));
      await vi.advanceTimersByTimeAsync(5000);
      streams[0].dispatchEvent(new Event('open'));
    }

    expect(mocks.setSseLost).not.toHaveBeenCalledWith(true);
  });

  it('reports a lost stream, then clears it and refetches once the stream returns', async () => {
    streams[0].dispatchEvent(new Event('error'));
    await vi.advanceTimersByTimeAsync(11999);
    expect(mocks.setSseLost).not.toHaveBeenCalledWith(true);
    await vi.advanceTimersByTimeAsync(1);
    expect(mocks.setSseLost).toHaveBeenLastCalledWith(true);
    expect(mocks.markSseReconnect).not.toHaveBeenCalled();

    streams[0].dispatchEvent(new Event('open'));
    await vi.advanceTimersByTimeAsync(250);
    expect(mocks.setSseLost).toHaveBeenLastCalledWith(false);
    expect(mocks.markSseReconnect).toHaveBeenCalledOnce();
  });

  it('reopens a stream the browser gave up on, which it would otherwise never do', async () => {
    streams[0].readyState = EventSource.CLOSED;
    streams[0].dispatchEvent(new Event('error'));
    await vi.advanceTimersByTimeAsync(5000);

    expect(streams[0].close).toHaveBeenCalledOnce();
    expect(mocks.on).toHaveBeenCalledTimes(2);
  });

  it('does not report a lost stream or reopen it once the session has ended', async () => {
    mocks.auth.isAuthenticated = false;
    mocks.auth.isSessionExpired = true;
    streams[0].readyState = EventSource.CLOSED;
    streams[0].dispatchEvent(new Event('error'));
    await vi.advanceTimersByTimeAsync(10000);

    expect(mocks.setSseLost).not.toHaveBeenCalledWith(true);
    expect(mocks.on).toHaveBeenCalledOnce();
  });

  it('keeps the stream of an anonymous visitor alive without loading user data', async () => {
    mocks.auth.isAuthenticated = false;
    streams[0].dispatchEvent(new Event('open'));
    await vi.advanceTimersByTimeAsync(250);
    expect(mocks.markSseReconnect).toHaveBeenCalledOnce();
    expect(mocks.load).not.toHaveBeenCalled();
    expect(mocks.refreshWatches).not.toHaveBeenCalled();

    streams[0].readyState = EventSource.CLOSED;
    streams[0].dispatchEvent(new Event('error'));
    await vi.advanceTimersByTimeAsync(5000);
    expect(mocks.on).toHaveBeenCalledTimes(2);
  });

  it('refreshes watches on reconnect', async () => {
    streams[0].dispatchEvent(new Event('open'));
    await vi.advanceTimersByTimeAsync(250);
    expect(mocks.refreshWatches).toHaveBeenCalledOnce();
  });

  it('refreshes watches only for finished pipelines of a watched key', () => {
    // no watches loaded: no refetch for any pipeline in the fleet
    finish(1, { event: 'push', branch: 'main' });
    expect(mocks.refreshWatches).not.toHaveBeenCalled();

    mocks.watchItems.value = [{ watch: { repo_id: 1, event: 'push', target: 'main' } }];
    finish(1, { event: 'push', branch: 'dev' });
    finish(2, { event: 'push', branch: 'main' });
    finish(1, { event: 'pull_request', branch: 'main' });
    finish(1, { event: 'push', branch: 'main', status: 'running' });
    expect(mocks.refreshWatches).not.toHaveBeenCalled();

    finish(1, { event: 'push', branch: 'main' });
    expect(mocks.refreshWatches).toHaveBeenCalledOnce();
  });
});
