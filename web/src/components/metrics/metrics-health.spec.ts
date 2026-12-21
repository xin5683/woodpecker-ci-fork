import { describe, expect, it } from 'vitest';

import type { Metrics, Repo } from '~/lib/api/types';

import {
  failingRepos,
  fillDailyGaps,
  percentChange,
  periodLabel,
  periodTotals,
  previousWindow,
  rangeDays,
  trendBucket,
} from './metrics-health';

const NOW = Date.UTC(2026, 10, 5, 12);
const NOW_SECONDS = NOW / 1000;
const DAY = 86_400;

describe('previousWindow', () => {
  it('has no previous period for all time', () => {
    expect(previousWindow({}, NOW)).toBeUndefined();
  });

  it('takes the stretch of equal length before an open range', () => {
    const after = NOW_SECONDS - 30 * DAY;
    expect(previousWindow({ after }, NOW)).toEqual({ after: after - 30 * DAY, before: after });
  });

  it('measures a closed range from its own end', () => {
    expect(previousWindow({ after: 1000, before: 1500 }, NOW)).toEqual({ after: 500, before: 1000 });
  });
});

describe('trendBucket', () => {
  it.each([
    [undefined, 'week'],
    [7, 'day'],
    [30, 'day'],
    [90, 'week'],
    [365, 'week'],
    [800, 'month'],
  ])('picks a bucket for %s days', (days, bucket) => {
    const range = days === undefined ? {} : { after: NOW_SECONDS - days * DAY };
    expect(trendBucket(range, NOW)).toBe(bucket);
  });
});

describe('percentChange', () => {
  it.each([
    [150, 100, 50],
    [50, 100, -50],
    [100, 100, 0],
    [10, 0, undefined],
    [10, undefined, undefined],
  ])('compares %s with %s', (current, previous, expected) => {
    expect(percentChange(current, previous)).toBe(expected);
  });
});

describe('periodTotals', () => {
  it('adds up the repositories of the period', () => {
    const metrics = {
      total_pipelines: 999,
      repo_details: [
        { pipeline_count: 2, total_build_time: 10 },
        { pipeline_count: 3, total_build_time: 20 },
      ],
    } as Metrics;
    expect(periodTotals(metrics)).toEqual({ pipelines: 5, buildTime: 30 });
  });

  it('copes with an empty response', () => {
    expect(periodTotals(undefined)).toEqual({ pipelines: 0, buildTime: 0 });
  });
});

describe('fillDailyGaps', () => {
  const range = { after: Date.UTC(2026, 10, 1, 12) / 1000, before: Date.UTC(2026, 10, 4, 12) / 1000 };
  const points = [
    { key: '2026-11-01', label: '2026-11-01', value: 3 },
    { key: '2026-11-04', label: '2026-11-04', value: 5 },
  ];

  it('shows days without runs as the given value', () => {
    expect(fillDailyGaps(points, range, 0, NOW)).toEqual([
      { key: '2026-11-01', value: 3 },
      { key: '2026-11-02', value: 0 },
      { key: '2026-11-03', value: 0 },
      { key: '2026-11-04', value: 5 },
    ]);
  });

  it('keeps the points of an unbounded range as they are', () => {
    expect(fillDailyGaps(points, {}, null, NOW)).toHaveLength(2);
  });
});

describe('periodLabel', () => {
  it.each([
    ['2026-11-05', 'Nov 5'],
    ['2026-11', 'Nov 2026'],
    ['2026-W45', '2026-W45'],
  ])('labels %s', (key, label) => {
    expect(periodLabel(key, 'en')).toBe(label);
  });
});

describe('rangeDays', () => {
  it('is unknown for all time', () => {
    expect(rangeDays({}, NOW)).toBeUndefined();
  });

  it('counts whole days and never returns zero', () => {
    expect(rangeDays({ after: NOW_SECONDS - 7 * DAY }, NOW)).toBe(7);
    expect(rangeDays({ after: NOW_SECONDS - 60 }, NOW)).toBe(1);
  });
});

describe('failingRepos', () => {
  const repo = (id: number, status?: string, created = 0) =>
    ({ id, last_pipeline: status === undefined ? undefined : { status, created } }) as Repo;

  it('keeps failed and errored repositories, newest first', () => {
    const repos = [repo(1, 'failure', 1), repo(2, 'success'), repo(3, 'error', 2), repo(4), repo(5, 'killed')];
    expect(failingRepos(repos).map((r) => r.id)).toEqual([3, 1]);
  });
});
