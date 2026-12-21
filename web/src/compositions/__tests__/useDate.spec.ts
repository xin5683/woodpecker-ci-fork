import { describe, expect, it } from 'vitest';

import { useDate } from '../useDate';

describe('useDate', () => {
  it('formats absolute dates the same way everywhere', () => {
    const { toLocaleString } = useDate();

    expect(toLocaleString(new Date(2026, 10, 5, 7, 5, 9))).toBe('2026-11-05 07:05:09');
  });
});
