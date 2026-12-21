import { describe, expect, it } from 'vitest';

import { parseLogRetention, resolveLogRetention, serializeLogRetention } from './log-retention';

describe('parseLogRetention', () => {
  it.each([
    ['', undefined, { mode: 'forever' }],
    ['', 0, { mode: 'forever' }],
    ['', -1, { mode: 'forever' }],
    ['-1h', -1, { mode: 'forever' }],
    ['nonsense', -1, { mode: 'forever' }],
    ['720h', -1, { mode: 'age', age: 30, unit: 'd' }],
    ['720h', 0, { mode: 'age', age: 30, unit: 'd' }],
    ['36h', -1, { mode: 'age', age: 36, unit: 'h' }],
    ['90m', -1, { mode: 'age', age: 90, unit: 'm' }],
    ['1h30m', -1, { mode: 'age', age: 90, unit: 'm' }],
    ['1.5h', -1, { mode: 'age', age: 90, unit: 'm' }],
    ['', 90, { mode: 'count', count: 90 }],
    ['168h', 20, { mode: 'age_and_count', age: 7, unit: 'd', count: 20 }],
  ])('reads %j with minimum %j', (duration, keepMin, expected) => {
    expect(parseLogRetention(duration, keepMin)).toMatchObject(expected);
  });
});

describe('serializeLogRetention', () => {
  it.each([
    [{ mode: 'forever', unit: 'd', age: 30, count: 90 }, '', -1],
    [{ mode: 'age', unit: 'd', age: 30, count: 90 }, '720h', -1],
    [{ mode: 'age', unit: 'h', age: 36 }, '36h', -1],
    [{ mode: 'age', unit: 'm', age: 90 }, '90m', -1],
    [{ mode: 'count', unit: 'd', age: 30, count: 90 }, '', 90],
    [{ mode: 'age_and_count', unit: 'd', age: 7, count: 20 }, '168h', 20],
  ] as const)('writes %j', (retention, logs_keep_duration, logs_keep_min) => {
    expect(serializeLogRetention(retention)).toEqual({ logs_keep_duration, logs_keep_min });
  });

  it('keeps the meaning of a stored value through a round trip', () => {
    expect(serializeLogRetention(parseLogRetention('168h', 20))).toEqual({
      logs_keep_duration: '168h',
      logs_keep_min: 20,
    });
  });
});

describe('resolveLogRetention', () => {
  it.each([
    ['2592000000ms', 90],
    ['.5h', -1],
    ['720h0m0s', 90],
    ['1h30s', 0],
    ['', -1],
  ])('keeps %s and %s verbatim when the form did not change', (duration, keepMin) => {
    const current = { logs_keep_duration: String(duration), logs_keep_min: Number(keepMin) };
    const form = parseLogRetention(current.logs_keep_duration, current.logs_keep_min);
    expect(resolveLogRetention(form, current)).toEqual(current);
  });

  it('keeps a zero minimum the server left out of its response', () => {
    const form = parseLogRetention('720h', undefined);
    expect(resolveLogRetention(form, { logs_keep_duration: '720h' })).toEqual({
      logs_keep_duration: '720h',
      logs_keep_min: 0,
    });
  });

  it('reads the duration forms the server accepts instead of dropping the age limit', () => {
    expect(parseLogRetention('2592000000ms', 90)).toMatchObject({ mode: 'age_and_count', age: 30, unit: 'd' });
    expect(parseLogRetention('.5h', -1)).toMatchObject({ mode: 'age', age: 30, unit: 'm' });
  });

  it('writes the new value once retention changes', () => {
    const current = { logs_keep_duration: '2592000000ms', logs_keep_min: 90 };
    expect(resolveLogRetention({ mode: 'age', age: 7, unit: 'd' }, current)).toEqual({
      logs_keep_duration: '168h',
      logs_keep_min: -1,
    });
  });
});
