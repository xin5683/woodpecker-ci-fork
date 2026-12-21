import { beforeEach, describe, expect, it, vi } from 'vitest';

import { chunkLoadFailure, handleChunkLoadError, isChunkLoadError } from './chunk-load';

const failure = new TypeError('Failed to fetch dynamically imported module: /assets/Pipeline-abc.js');

describe('isChunkLoadError', () => {
  it.each([
    'Failed to fetch dynamically imported module: https://crow.example/assets/a.js',
    'error loading dynamically imported module: https://crow.example/assets/a.js',
    'Importing a module script failed.',
    'Unable to preload CSS for /assets/a.css',
    'Loading chunk 12 failed.',
    'Loading CSS chunk 12 failed.',
  ])('recognises %s', (message) => {
    expect(isChunkLoadError(new TypeError(message))).toBe(true);
  });

  it('ignores other navigation errors', () => {
    expect(isChunkLoadError(new Error('Session expired'))).toBe(false);
    expect(isChunkLoadError('Failed to fetch dynamically imported module')).toBe(false);
  });
});

describe('handleChunkLoadError', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    sessionStorage.clear();
    chunkLoadFailure.value = undefined;
  });

  it('reloads the target once', () => {
    const reload = vi.fn();

    handleChunkLoadError(failure, '/repos/1', reload);

    expect(reload).toHaveBeenCalledExactlyOnceWith('/repos/1');
    expect(chunkLoadFailure.value).toBeUndefined();
  });

  it('shows the failure instead of reloading again after the reload', () => {
    const reload = vi.fn();

    handleChunkLoadError(failure, '/repos/1', reload);
    handleChunkLoadError(failure, '/repos/1', reload);
    handleChunkLoadError(failure, '/repos/2', reload);

    expect(reload).toHaveBeenCalledOnce();
    expect(chunkLoadFailure.value).toEqual({ href: '/repos/2', message: failure.message });
  });

  it('never reloads automatically when the attempt cannot be recorded', () => {
    const reload = vi.fn();
    vi.stubGlobal('sessionStorage', {
      getItem: () => null,
      setItem: () => {
        throw new DOMException('denied', 'SecurityError');
      },
    });

    handleChunkLoadError(failure, '/repos/1', reload);

    expect(reload).not.toHaveBeenCalled();
    expect(chunkLoadFailure.value?.href).toBe('/repos/1');
  });

  it('allows another automatic reload for a later deployment', () => {
    const reload = vi.fn();
    const now = vi.spyOn(Date, 'now').mockReturnValue(1_000_000);

    handleChunkLoadError(failure, '/repos/1', reload);
    now.mockReturnValue(1_000_000 + 61_000);
    handleChunkLoadError(failure, '/repos/1', reload);

    expect(reload).toHaveBeenCalledTimes(2);
  });
});
