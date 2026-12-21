import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { notifyReadFailure, registerErrorState } from './toast-stack';

describe('notifyReadFailure', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('raises the toast when no view shows the failure', () => {
    const show = vi.fn();

    notifyReadFailure(show);
    expect(show).not.toHaveBeenCalled();

    vi.runAllTimers();
    expect(show).toHaveBeenCalledOnce();
  });

  it('drops the toast when an error state appears right after the failure', () => {
    const show = vi.fn();

    notifyReadFailure(show);
    const unregister = registerErrorState();
    vi.runAllTimers();
    unregister();

    expect(show).not.toHaveBeenCalled();
  });

  it('stays quiet while an error state is on screen and resumes after it left', () => {
    const show = vi.fn();
    const unregister = registerErrorState();

    notifyReadFailure(show);
    vi.runAllTimers();
    expect(show).not.toHaveBeenCalled();

    unregister();
    notifyReadFailure(show);
    vi.runAllTimers();
    expect(show).toHaveBeenCalledOnce();
  });
});
