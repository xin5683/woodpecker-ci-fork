import type { Metrics, MetricBucket, MetricPoint, MetricsTimeFilter, Repo } from '~/lib/api/types';

const DAY_SECONDS = 86_400;
const MAX_DAILY_SPAN_DAYS = 62;
const MAX_WEEKLY_SPAN_DAYS = 366;
const FAILED_STATUSES = new Set(['failure', 'error']);

const DAY_KEY = /^\d{4}-\d{2}-\d{2}$/;
const MONTH_KEY = /^\d{4}-\d{2}$/;

function dayKey(seconds: number) {
  return new Date(seconds * 1000).toISOString().slice(0, 10);
}

function isUnbounded(range: MetricsTimeFilter) {
  return (range.after ?? 0) === 0;
}

export function lastDays(days: number, now = Date.now()): MetricsTimeFilter {
  return { after: Math.floor(now / 1000) - days * DAY_SECONDS };
}

// The stretch of equal length right before the selected range. "All time" has none.
export function previousWindow(range: MetricsTimeFilter, now = Date.now()): MetricsTimeFilter | undefined {
  if (range.after === undefined || isUnbounded(range)) return undefined;
  const end = range.before ?? Math.floor(now / 1000);
  return { after: range.after - (end - range.after), before: range.after };
}

export function trendBucket(range: MetricsTimeFilter, now = Date.now()): MetricBucket {
  if (range.after === undefined || isUnbounded(range)) return 'week';
  const end = range.before ?? Math.floor(now / 1000);
  const days = (end - range.after) / DAY_SECONDS;
  if (days <= MAX_DAILY_SPAN_DAYS) return 'day';
  return days <= MAX_WEEKLY_SPAN_DAYS ? 'week' : 'month';
}

export function rangeDays(range: MetricsTimeFilter, now = Date.now()): number | undefined {
  if (range.after === undefined || isUnbounded(range)) return undefined;
  const end = range.before ?? Math.floor(now / 1000);
  return Math.max(1, Math.round((end - range.after) / DAY_SECONDS));
}

// Undefined when there is no baseline to compare with, which is not the same as no change.
export function percentChange(current: number, previous: number | undefined): number | undefined {
  if (previous === undefined || previous <= 0) return undefined;
  return ((current - previous) / previous) * 100;
}

export function periodTotals(metrics: Metrics | undefined) {
  const repos = metrics?.repo_details ?? [];
  return {
    pipelines: repos.reduce((total, repo) => total + (repo.pipeline_count || 0), 0),
    buildTime: repos.reduce((total, repo) => total + (repo.total_build_time || 0), 0),
  };
}

// The server only returns days with runs, which would read as an unbroken busy stretch.
export function fillDailyGaps(
  points: MetricPoint[],
  range: MetricsTimeFilter,
  empty: number | null,
  now = Date.now(),
): { key: string; value: number | null }[] {
  const known = new Map(points.map((point) => [point.key, point.value]));
  if (range.after === undefined || isUnbounded(range)) return points.map(({ key, value }) => ({ key, value }));

  const end = range.before ?? Math.floor(now / 1000);
  const filled: { key: string; value: number | null }[] = [];
  for (let day = range.after; dayKey(day) <= dayKey(end); day += DAY_SECONDS) {
    const key = dayKey(day);
    filled.push({ key, value: known.get(key) ?? empty });
  }
  return filled;
}

export function periodLabel(key: string, locale: string) {
  if (DAY_KEY.test(key)) {
    return new Intl.DateTimeFormat(locale, { month: 'short', day: 'numeric', timeZone: 'UTC' }).format(new Date(key));
  }
  if (MONTH_KEY.test(key)) {
    return new Intl.DateTimeFormat(locale, { month: 'short', year: 'numeric', timeZone: 'UTC' }).format(
      new Date(`${key}-01`),
    );
  }
  return key;
}

export function failingRepos(repos: Repo[]) {
  return repos
    .filter((repo) => repo.last_pipeline && FAILED_STATUSES.has(repo.last_pipeline.status))
    .toSorted((a, b) => (b.last_pipeline?.created ?? 0) - (a.last_pipeline?.created ?? 0));
}
