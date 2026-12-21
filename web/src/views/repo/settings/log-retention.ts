export type LogRetentionMode = 'forever' | 'age' | 'count' | 'age_and_count';
export type LogRetentionUnit = 'm' | 'h' | 'd';

export interface LogRetention {
  mode: LogRetentionMode;
  age?: number;
  unit: LogRetentionUnit;
  count?: number;
}

export interface LogRetentionSettings {
  logs_keep_duration: string;
  logs_keep_min: number;
}

export const DEFAULT_LOG_RETENTION_AGE_DAYS = 30;
export const DEFAULT_LOG_RETENTION_COUNT = 90;

// The server has no value for "no minimum" other than a negative number.
const NO_MINIMUM = -1;
const MINUTES_PER_HOUR = 60;
const MINUTES_PER_DAY = 1440;

// Everything time.ParseDuration accepts on the server, so a value set through the API or an
// older UI is shown as it is rather than read as "no age limit".
const GO_DURATION = /^\+?(?:(?:\d+(?:\.\d*)?|\.\d+)(?:ns|us|µs|μs|ms|[smh]))+$/;
const GO_DURATION_PART = /(\d+(?:\.\d*)?|\.\d+)(ns|us|µs|μs|ms|[smh])/g;
const UNIT_SECONDS: Record<string, number> = {
  h: 3600,
  m: 60,
  s: 1,
  ms: 1e-3,
  us: 1e-6,
  µs: 1e-6,
  μs: 1e-6,
  ns: 1e-9,
};

export function retentionUsesAge(mode: LogRetentionMode) {
  return mode === 'age' || mode === 'age_and_count';
}

export function retentionUsesCount(mode: LogRetentionMode) {
  return mode === 'count' || mode === 'age_and_count';
}

function durationMinutes(duration: string | undefined) {
  if (duration === undefined || !GO_DURATION.test(duration)) return 0;
  let seconds = 0;
  for (const [, amount, unit] of duration.matchAll(GO_DURATION_PART)) {
    seconds += Number(amount) * UNIT_SECONDS[unit];
  }
  return Math.round((seconds / 60) * 1e6) / 1e6;
}

function largestWholeUnit(minutes: number): { age: number; unit: LogRetentionUnit } {
  if (minutes % MINUTES_PER_DAY === 0) return { age: minutes / MINUTES_PER_DAY, unit: 'd' };
  if (minutes % MINUTES_PER_HOUR === 0) return { age: minutes / MINUTES_PER_HOUR, unit: 'h' };
  return { age: minutes, unit: 'm' };
}

export function parseLogRetention(duration: string | undefined, keepMin: number | undefined): LogRetention {
  const minutes = durationMinutes(duration);
  const count = keepMin !== undefined && keepMin > 0 ? keepMin : undefined;
  if (minutes > 0) {
    return { mode: count === undefined ? 'age' : 'age_and_count', ...largestWholeUnit(minutes), count };
  }
  return { mode: count === undefined ? 'forever' : 'count', unit: 'd', count };
}

export function serializeLogRetention({ mode, age, unit, count }: LogRetention): LogRetentionSettings {
  let logs_keep_duration = '';
  if (retentionUsesAge(mode) && age !== undefined) {
    logs_keep_duration = unit === 'd' ? `${age * 24}h` : `${age}${unit}`;
  }
  const logs_keep_min = retentionUsesCount(mode) && count !== undefined ? count : NO_MINIMUM;
  return { logs_keep_duration, logs_keep_min };
}

// A save that did not touch retention must send back exactly what the server holds. Rewriting
// it could change an expression this form cannot show faithfully, and with it what gets purged.
export function resolveLogRetention(
  form: LogRetention,
  current: { logs_keep_duration?: string; logs_keep_min?: number },
): LogRetentionSettings {
  const shown = parseLogRetention(current.logs_keep_duration, current.logs_keep_min);
  const unchanged =
    form.mode === shown.mode &&
    (!retentionUsesAge(form.mode) || (form.age === shown.age && form.unit === shown.unit)) &&
    (!retentionUsesCount(form.mode) || form.count === shown.count);
  if (unchanged) {
    // The server leaves a zero minimum out of its response.
    return { logs_keep_duration: current.logs_keep_duration ?? '', logs_keep_min: current.logs_keep_min ?? 0 };
  }
  return serializeLogRetention(form);
}
