import { flushPromises, shallowMount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { createI18n } from 'vue-i18n';

import en from '~/assets/locales/en.json';

import CronsCalendar from './CronsCalendar.vue';

const getPipelineList = vi.hoisted(() => vi.fn());

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getPipelineList }),
}));

vi.mock('vue-router', () => ({
  RouterLink: { template: '<a><slot /></a>' },
  useRoute: () => ({ params: { repoId: '1' } }),
}));

function mountCalendar(locale = 'en') {
  const i18n = createI18n({ legacy: false, locale, fallbackLocale: 'en', messages: { en } });
  return shallowMount(CronsCalendar, {
    props: { crons: [] },
    global: {
      plugins: [i18n],
      stubs: {
        ContextMenu: { template: '<slot />' },
        ContextMenuTrigger: { template: '<slot />' },
        ContextMenuContent: true,
      },
    },
  });
}

describe('cronsCalendar', () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: new Date(2026, 10, 5, 12), toFake: ['Date'] });
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('en-US');
    getPipelineList.mockReset().mockResolvedValue([]);
    return () => {
      vi.useRealTimers();
      vi.restoreAllMocks();
    };
  });

  it('asks the server for the cron runs of the month, at most 50 per page', async () => {
    const full = Array.from({ length: 50 }, (_, i) => ({ id: i + 1, event: 'cron', created: 1793000000 }));
    getPipelineList.mockResolvedValueOnce(full).mockResolvedValueOnce([]);
    mountCalendar();
    await flushPromises();

    expect(getPipelineList).toHaveBeenCalledTimes(2);
    const [repoId, opts] = getPipelineList.mock.calls[0] as [number, { after: string; before: string }];
    expect(repoId).toBe(1);
    expect(opts).toMatchObject({ event: 'cron', page: 1, perPage: 50 });
    expect(new Date(opts.after).getTime()).toBeLessThan(new Date(2026, 10, 1).getTime());
    expect(new Date(opts.before).getTime()).toBeGreaterThan(new Date(2026, 10, 30, 23, 59, 59).getTime());
    expect(getPipelineList.mock.calls[1][1]).toMatchObject({ page: 2, perPage: 50 });
  });

  it('labels every weekday column', async () => {
    const wrapper = mountCalendar();
    await flushPromises();
    const headers = wrapper.findAll('[role="columnheader"]');
    expect(headers.map((header) => header.text())).toEqual(['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']);
    expect(headers[0].attributes('aria-label')).toBe('Sunday');
  });

  it('puts each date under its own weekday', async () => {
    const wrapper = mountCalendar();
    await flushPromises();
    const firstWeek = wrapper.findAll('[role="row"]')[1].findAll('[role="gridcell"]');
    // 1 November 2026 is a Sunday.
    expect(firstWeek[0].text()).toContain('1');
  });

  it('starts the week on the day of the browser region', async () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('en-GB');
    const wrapper = mountCalendar();
    await flushPromises();
    expect(wrapper.find('[role="columnheader"]').text()).toBe('Mon');
    const firstWeek = wrapper.findAll('[role="row"]')[1].findAll('[role="gridcell"]');
    // The week of 1 November opens on Monday 26 October.
    expect(firstWeek[0].text()).toContain('26');
    expect(firstWeek[6].text()).toContain('1');
  });

  it('exposes six rows of seven cells and marks today', async () => {
    const wrapper = mountCalendar();
    await flushPromises();
    const rows = wrapper.findAll('[role="row"]').slice(1);
    expect(rows).toHaveLength(6);
    expect(rows.every((row) => row.findAll('[role="gridcell"]').length === 7)).toBe(true);
    const today = wrapper.find('[aria-current="date"]');
    expect(today.text()).toContain('Thursday, November 5, 2026');
    expect(today.attributes('tabindex')).toBe('0');
  });

  it('moves between day cells with the arrow keys', async () => {
    const wrapper = mountCalendar();
    await flushPromises();
    await wrapper.find('[aria-current="date"]').trigger('keydown', { key: 'ArrowRight' });
    await nextTick();
    expect(wrapper.find('[tabindex="0"]').text()).toContain('November 6, 2026');
    await wrapper.find('[tabindex="0"]').trigger('keydown', { key: 'ArrowDown' });
    await nextTick();
    expect(wrapper.find('[tabindex="0"]').text()).toContain('November 13, 2026');
  });
});
