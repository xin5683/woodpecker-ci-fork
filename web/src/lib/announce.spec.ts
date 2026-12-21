import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { announce, announcement } from './announce';

describe('announce', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    announcement.value = '';
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('empties the region first, so that the same message is read out again', async () => {
    announce('Secret deleted');
    await vi.runAllTimersAsync();
    expect(announcement.value).toBe('Secret deleted');

    announce('Secret deleted');
    expect(announcement.value).toBe('');
    await vi.runAllTimersAsync();
    expect(announcement.value).toBe('Secret deleted');
  });
});
