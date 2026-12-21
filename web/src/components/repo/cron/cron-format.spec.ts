import { describe, expect, it } from 'vitest';
import { createI18n } from 'vue-i18n';

import en from '~/assets/locales/en.json';

import { describeCronSchedule, firstDayOfWeek, weekHeader } from './cron-format';

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
const context = { t: i18n.global.t as (key: string, params?: Record<string, unknown>) => string, locale: 'en' };

describe('describeCronSchedule', () => {
  it.each([
    ['* * * * *', 'Every minute'],
    ['*/1 * * * *', 'Every minute'],
    ['*/30 * * * *', 'Every 30 minutes'],
    ['0 * * * *', 'Every hour'],
    ['15 * * * *', 'Every hour at :15'],
    ['0,30 * * * *', 'Every hour at :00 and :30'],
    ['0 */6 * * *', 'Every 6 hours'],
    ['5 */2 * * *', 'Every 2 hours at :05'],
    ['0 2 * * *', 'Daily at 02:00 UTC'],
    ['30 8,20 * * *', 'Daily at 08:30 and 20:30 UTC'],
    ['0 9-17 * * *', 'Every hour from 09:00 to 17:00 UTC'],
    ['0 6 * * 1', 'Every Monday at 06:00 UTC'],
    ['0 6 * * MON', 'Every Monday at 06:00 UTC'],
    ['0 6 * * mon,thu', 'Every Monday and Thursday at 06:00 UTC'],
    ['0 9 * * 1-5', 'Weekdays at 09:00 UTC'],
    ['0 9 * * 6,0', 'Weekends at 09:00 UTC'],
    ['0 9 * * 0-6', 'Daily at 09:00 UTC'],
    ['0 0 1 * *', 'Monthly on day 1 at 00:00 UTC'],
    ['0 0 1,15 * *', 'Monthly on days 1 and 15 at 00:00 UTC'],
    ['0 0 1 */3 *', 'Every 3 months on day 1 at 00:00 UTC'],
    ['0 0 25 12 *', 'Yearly on December 25 at 00:00 UTC'],
    ['0 0 1 jan *', 'Yearly on January 1 at 00:00 UTC'],
    ['  0   2 * * *  ', 'Daily at 02:00 UTC'],
    ['@hourly', 'Every hour'],
    ['@daily', 'Daily at 00:00 UTC'],
    ['@midnight', 'Daily at 00:00 UTC'],
    ['@weekly', 'Every Sunday at 00:00 UTC'],
    ['@monthly', 'Monthly on day 1 at 00:00 UTC'],
    ['@yearly', 'Yearly on January 1 at 00:00 UTC'],
    ['@annually', 'Yearly on January 1 at 00:00 UTC'],
    ['@every 90m', 'Every 1h 30m'],
    ['@every 1h30m', 'Every 1h 30m'],
    ['@every 45s', 'Every 45s'],
  ])('describes %s', (schedule, expected) => {
    expect(describeCronSchedule(schedule, context)).toBe(expected);
  });

  it.each([
    [undefined],
    [''],
    ['   '],
    ['not a cron'],
    ['0 0 31 2 *'],
    ['0 0 31 4 *'],
    ['* * * *'],
    ['* * * * * *'],
    ['61 * * * *'],
    ['0 24 * * *'],
    ['0 0 32 * *'],
    ['0 0 * 13 *'],
    ['0 0 * * 8'],
    ['0 0 * * FUNDAY'],
    ['*/0 * * * *'],
    ['*/x * * * *'],
    ['5-1 * * * *'],
    ['1-2-3 * * * *'],
    ['1/2/3 * * * *'],
    ['@sometimes'],
    ['@every soon'],
    ['@every 10ms'],
    ['TZ=Asia/Tokyo 0 6 * * *'],
    // Valid, but the wording would be vague or misleading, so the expression speaks for itself.
    ['*/5 9-17 * * 1-5'],
    ['* 2 * * *'],
    ['0 0 13 * 5'],
    ['0 1,2,3,5,8 * * *'],
    ['0 0 * * */2'],
  ])('leaves %s undescribed', (schedule) => {
    expect(describeCronSchedule(schedule, context)).toBeUndefined();
  });
});

describe('weekHeader', () => {
  it('names all seven days from Sunday for en', () => {
    const header = weekHeader('en', 0);
    expect(header.map((day) => day.short)).toEqual(['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']);
    expect(header[0].long).toBe('Sunday');
  });

  it('starts on the given day and uses the locale for names', () => {
    const header = weekHeader('de', 1);
    expect(header.map((day) => day.day)).toEqual([1, 2, 3, 4, 5, 6, 0]);
    // CI's runtime has no German names, so ask Intl rather than hardcoding "Montag".
    const monday = new Date(Date.UTC(2024, 0, 1));
    expect(header[0].long).toBe(new Intl.DateTimeFormat('de', { weekday: 'long', timeZone: 'UTC' }).format(monday));
  });

  it.each([
    ['en-US', 0],
    ['en-GB', 1],
    ['de', 1],
    ['not a locale', 0],
  ])('finds the first day of the week for %s', (locale, expected) => {
    expect(firstDayOfWeek(locale)).toBe(expected);
  });
});
