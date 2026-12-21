import { useI18n } from 'vue-i18n';

let currentLocale = 'en';

const absoluteFormatters = new Map<string, Intl.DateTimeFormat>();

function buildAbsoluteFormatter(timeZone: string | undefined) {
  return new Intl.DateTimeFormat('en-CA', {
    timeZone,
    hourCycle: 'h23',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

function absoluteFormatter(): Intl.DateTimeFormat {
  const timeZone = window.CROW_USER?.timezone ?? '';
  let formatter = absoluteFormatters.get(timeZone);
  if (!formatter) {
    try {
      formatter = buildAbsoluteFormatter(timeZone === '' ? undefined : timeZone);
    } catch {
      // A zone this browser does not know must not take the page down with it.
      formatter = buildAbsoluteFormatter(undefined);
    }
    absoluteFormatters.set(timeZone, formatter);
  }
  return formatter;
}

// The one absolute format of the UI, in the user's time zone setting or else the
// browser's: 2026-11-05 07:15:36. Lists show relative times with this value on hover.
function toLocaleString(date: Date) {
  const parts = Object.fromEntries(
    absoluteFormatter()
      .formatToParts(date)
      .map(({ type, value }) => [type, value]),
  );
  return `${parts.year}-${parts.month}-${parts.day} ${parts.hour}:${parts.minute}:${parts.second}`;
}

function timeAgo(date: number) {
  const seconds = Math.floor((Date.now() - date) / 1000);

  const formatter = new Intl.RelativeTimeFormat(currentLocale);

  let interval = seconds / 31536000;
  if (interval > 1) {
    return formatter.format(-Math.round(interval), 'year');
  }
  interval = seconds / 2592000;
  if (interval > 1) {
    return formatter.format(-Math.round(interval), 'month');
  }
  interval = seconds / 86400;
  if (interval > 1) {
    return formatter.format(-Math.round(interval), 'day');
  }
  interval = seconds / 3600;
  if (interval > 1) {
    return formatter.format(-Math.round(interval), 'hour');
  }
  interval = seconds / 60;
  if (interval > 0.5) {
    return formatter.format(-Math.round(interval), 'minute');
  }
  return useI18n().t('time.just_now');
}

function durationPart(value: number, unit: 'day' | 'hour' | 'minute' | 'second') {
  return new Intl.NumberFormat(currentLocale, { style: 'unit', unit, unitDisplay: 'narrow' }).format(value);
}

// The one duration format of the UI: 52s, 6m 52s, 1h 5m, 2d 3h.
function prettyDuration(durationMs: number) {
  const total = Math.max(0, Math.floor(durationMs / 1000));
  const days = Math.floor(total / 86400);
  const hours = Math.floor(total / 3600) % 24;
  const minutes = Math.floor(total / 60) % 60;
  const seconds = total % 60;

  if (days > 0) {
    return `${durationPart(days, 'day')} ${durationPart(hours, 'hour')}`;
  }
  if (hours > 0) {
    return `${durationPart(hours, 'hour')} ${durationPart(minutes, 'minute')}`;
  }
  if (minutes > 0) {
    return `${durationPart(minutes, 'minute')} ${durationPart(seconds, 'second')}`;
  }
  return durationPart(seconds, 'second');
}

export function useDate() {
  async function setDateLocale(locale: string) {
    currentLocale = locale;
  }

  return {
    toLocaleString,
    timeAgo,
    prettyDuration,
    setDateLocale,
  };
}
