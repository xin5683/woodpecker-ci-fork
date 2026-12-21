import { afterEach, describe, expect, it } from 'vitest';

import { useDate } from './useDate';

const { prettyDuration, toLocaleString } = useDate();

describe('prettyDuration', () => {
  it.each([
    [0, '0s'],
    [52_000, '52s'],
    [60_000, '1m 0s'],
    [412_000, '6m 52s'],
    [3_900_000, '1h 5m'],
    [183_600_000, '2d 3h'],
  ])('formats %i ms as %s', (ms, expected) => {
    expect(prettyDuration(ms)).toBe(expected);
  });

  it('treats a clock running slightly behind as no time at all', () => {
    expect(prettyDuration(-1500)).toBe('0s');
  });
});

describe('toLocaleString', () => {
  const instant = new Date('2026-11-05T07:15:36Z');

  afterEach(() => {
    window.CROW_USER = undefined;
  });

  it('uses the time zone of the user setting', () => {
    window.CROW_USER = { timezone: 'Asia/Tokyo' } as Window['CROW_USER'];
    expect(toLocaleString(instant)).toBe('2026-11-05 16:15:36');

    window.CROW_USER = { timezone: 'America/New_York' } as Window['CROW_USER'];
    expect(toLocaleString(instant)).toBe('2026-11-05 02:15:36');
  });

  it('writes midnight as 00, not 24', () => {
    window.CROW_USER = { timezone: 'UTC' } as Window['CROW_USER'];
    expect(toLocaleString(new Date('2026-11-05T00:05:00Z'))).toBe('2026-11-05 00:05:00');
  });

  it('falls back to the browser for a zone it does not know', () => {
    window.CROW_USER = { timezone: 'Not/AZone' } as Window['CROW_USER'];
    expect(toLocaleString(instant)).toMatch(/^2026-11-0\d \d{2}:\d{2}:\d{2}$/);
  });
});
