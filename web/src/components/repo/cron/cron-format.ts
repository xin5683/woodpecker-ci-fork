import { useDate } from '~/compositions/useDate';

type Translate = (key: string, params?: Record<string, unknown>) => string;

export interface CronFormatContext {
  t: Translate;
  locale: string;
}

const SUNDAY_UTC = Date.UTC(2024, 0, 7);
const DAY_MS = 86_400_000;
const WEEKDAYS = ['SUN', 'MON', 'TUE', 'WED', 'THU', 'FRI', 'SAT'];
const MONTHS = ['', 'JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN', 'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC'];
const MAX_LISTED_TIMES = 4;

const WHITESPACE = /\s+/;
const EVERY_MACRO = /^@every\s+(\S+)$/;
const GO_DURATION = /^(?:\d+(?:\.\d+)?(?:ms|[hms]))+$/;
const GO_DURATION_PART = /(\d+(?:\.\d+)?)(ms|[hms])/g;
const CRON_NUMBER = /^\d+$/;

const MACROS: Record<string, string> = {
  '@yearly': '0 0 1 1 *',
  '@annually': '0 0 1 1 *',
  '@monthly': '0 0 1 * *',
  '@weekly': '0 0 * * 0',
  '@daily': '0 0 * * *',
  '@midnight': '0 0 * * *',
  '@hourly': '0 * * * *',
};

const DURATION_UNIT_MS: Record<string, number> = { h: 3_600_000, m: 60_000, s: 1000, ms: 1 };

type Field = { kind: 'any' } | { kind: 'step'; step: number } | { kind: 'values'; values: number[] };

// The weekday a calendar week starts on for a locale, 0 being Sunday.
export function firstDayOfWeek(locale: string): number {
  try {
    const parsed = new Intl.Locale(locale) as Intl.Locale & {
      getWeekInfo?: () => { firstDay: number };
      weekInfo?: { firstDay: number };
    };
    const firstDay = (parsed.getWeekInfo?.() ?? parsed.weekInfo)?.firstDay;
    return firstDay === undefined ? 0 : firstDay % 7;
  } catch {
    return 0;
  }
}

export function weekdayName(day: number, locale: string, style: 'short' | 'long' = 'short'): string {
  return new Intl.DateTimeFormat(locale, { weekday: style, timeZone: 'UTC' }).format(
    new Date(SUNDAY_UTC + day * DAY_MS),
  );
}

// The seven column headings of a month grid, from the locale's first day of the week.
export function weekHeader(locale: string, weekStart = firstDayOfWeek(locale)) {
  return Array.from({ length: 7 }, (_, offset) => {
    const day = (weekStart + offset) % 7;
    return { day, short: weekdayName(day, locale), long: weekdayName(day, locale, 'long') };
  });
}

function parseValue(raw: string, names?: string[]): number {
  if (CRON_NUMBER.test(raw)) {
    return Number(raw);
  }
  return names?.indexOf(raw.toUpperCase()) ?? -1;
}

function expandPart(part: string, min: number, max: number, names?: string[]): number[] | undefined {
  const [range, stepText, extra] = part.split('/');
  if (extra !== undefined) return undefined;
  const step = stepText === undefined ? 1 : Number(stepText);
  if (!Number.isInteger(step) || step < 1) return undefined;

  const [startText, endText, rest] = range.split('-');
  if (rest !== undefined) return undefined;
  const whole = startText === '*' && endText === undefined;
  const start = whole ? min : parseValue(startText, names);
  let end = start;
  if (whole) {
    end = max;
  } else if (endText !== undefined) {
    end = parseValue(endText, names);
  } else if (stepText !== undefined) {
    end = max;
  }
  if (start < min || end > max || start > end) return undefined;

  const values: number[] = [];
  for (let value = start; value <= end; value += step) {
    values.push(value);
  }
  return values;
}

function parseField(raw: string, min: number, max: number, names?: string[]): Field | undefined {
  if (raw === '*' || raw === '?') {
    return { kind: 'any' };
  }
  const step = raw.startsWith('*/') ? Number(raw.slice(2)) : undefined;
  if (step !== undefined) {
    if (!Number.isInteger(step) || step < 1) return undefined;
    return step === 1 ? { kind: 'any' } : { kind: 'step', step };
  }

  const values = new Set<number>();
  for (const part of raw.split(',')) {
    const expanded = expandPart(part, min, max, names);
    if (!expanded) return undefined;
    for (const value of expanded) {
      values.add(value);
    }
  }
  if (values.size === max - min + 1) {
    return { kind: 'any' };
  }
  return { kind: 'values', values: [...values].toSorted((a, b) => a - b) };
}

function clock(hour: number, minute: number) {
  return `${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;
}

function list(items: string[], locale: string) {
  return new Intl.ListFormat(locale, { style: 'long', type: 'conjunction' }).format(items);
}

function isContiguous(values: number[]) {
  return values.every((value, index) => index === 0 || value === values[index - 1] + 1);
}

function describeDuration(duration: string, t: Translate): string | undefined {
  if (!GO_DURATION.test(duration)) return undefined;
  let total = 0;
  for (const [, amount, unit] of duration.matchAll(GO_DURATION_PART)) {
    total += Number(amount) * DURATION_UNIT_MS[unit];
  }
  if (total < 1000) return undefined;
  return t('repo.settings.crons.plain.every_duration', { duration: useDate().prettyDuration(total) });
}

function describeIntraday(minute: Field, hour: Field, t: Translate, locale: string): string | undefined {
  if (hour.kind === 'any') {
    if (minute.kind === 'any') return t('repo.settings.crons.plain.every_minute');
    if (minute.kind === 'step') return t('repo.settings.crons.plain.every_minutes', { count: minute.step });
    if (minute.values.length === 1 && minute.values[0] === 0) return t('repo.settings.crons.plain.every_hour');
    return t('repo.settings.crons.plain.every_hour_at', {
      minutes: list(
        minute.values.map((value) => `:${String(value).padStart(2, '0')}`),
        locale,
      ),
    });
  }
  if (hour.kind === 'step' && minute.kind === 'values' && minute.values.length === 1) {
    const [at] = minute.values;
    return at === 0
      ? t('repo.settings.crons.plain.every_hours', { count: hour.step })
      : t('repo.settings.crons.plain.every_hours_at', {
          count: hour.step,
          minutes: `:${String(at).padStart(2, '0')}`,
        });
  }
  if (
    hour.kind === 'values' &&
    hour.values.length > MAX_LISTED_TIMES &&
    isContiguous(hour.values) &&
    minute.kind === 'values' &&
    minute.values.length === 1
  ) {
    const [at] = minute.values;
    return t('repo.settings.crons.plain.every_hour_between', {
      from: clock(hour.values[0], at),
      to: clock(hour.values.at(-1) ?? 0, at),
    });
  }
  return undefined;
}

function describeDays(day: Field, month: Field, weekday: Field, times: string, t: Translate, locale: string) {
  if (day.kind === 'any' && month.kind === 'any') {
    if (weekday.kind === 'any') return t('repo.settings.crons.plain.daily', { times });
    if (weekday.kind === 'step') return undefined;
    const key = weekday.values.join(',');
    if (key === '1,2,3,4,5') return t('repo.settings.crons.plain.weekdays', { times });
    if (key === '0,6') return t('repo.settings.crons.plain.weekends', { times });
    return t('repo.settings.crons.plain.weekly', {
      days: list(
        weekday.values.map((value) => weekdayName(value, locale, 'long')),
        locale,
      ),
      times,
    });
  }

  if (weekday.kind !== 'any' || day.kind !== 'values') return undefined;
  const dayList = list(day.values.map(String), locale);
  const dayCount = day.values.length;

  const single = dayCount === 1;
  if (month.kind === 'any') {
    return single
      ? t('repo.settings.crons.plain.monthly', { days: dayList, times })
      : t('repo.settings.crons.plain.monthly_days', { days: dayList, times });
  }
  if (month.kind === 'step') {
    const params = { count: month.step, days: dayList, times };
    return single
      ? t('repo.settings.crons.plain.every_months', params)
      : t('repo.settings.crons.plain.every_months_days', params);
  }
  if (month.values.length === 1 && single) {
    // 2024 is a leap year, so February 29 counts as a real date.
    const candidate = new Date(Date.UTC(2024, month.values[0] - 1, day.values[0]));
    if (candidate.getUTCMonth() !== month.values[0] - 1) return undefined;
    const date = new Intl.DateTimeFormat(locale, { month: 'long', day: 'numeric', timeZone: 'UTC' }).format(candidate);
    return t('repo.settings.crons.plain.yearly', { date, times });
  }
  return undefined;
}

// Plain language for a schedule, or undefined when it cannot be put reliably into words.
// Callers then show the expression alone rather than a wrong or vague description.
export function describeCronSchedule(schedule: string | undefined, { t, locale }: CronFormatContext) {
  const expression = schedule?.trim() ?? '';
  if (expression === '') return undefined;

  const every = EVERY_MACRO.exec(expression);
  if (every !== null) return describeDuration(every[1], t);

  const fields = (MACROS[expression.toLowerCase()] ?? expression).split(WHITESPACE);
  if (fields.length !== 5) return undefined;

  const minute = parseField(fields[0], 0, 59);
  const hour = parseField(fields[1], 0, 23);
  const day = parseField(fields[2], 1, 31);
  const month = parseField(fields[3], 1, 12, MONTHS);
  const weekday = parseField(fields[4], 0, 6, WEEKDAYS);
  if (!minute || !hour || !day || !month || !weekday) return undefined;

  if (day.kind === 'any' && month.kind === 'any' && weekday.kind === 'any') {
    const intraday = describeIntraday(minute, hour, t, locale);
    if (intraday !== undefined) return intraday;
  }
  if (
    minute.kind !== 'values' ||
    minute.values.length !== 1 ||
    hour.kind !== 'values' ||
    hour.values.length > MAX_LISTED_TIMES
  ) {
    return undefined;
  }
  const times = list(
    hour.values.map((value) => clock(value, minute.values[0])),
    locale,
  );
  return describeDays(day, month, weekday, times, t, locale);
}
