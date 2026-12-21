import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';

import en from '~/assets/locales/en.json';

import MetricChart from './MetricChart.vue';
import { Line } from 'vue-chartjs';

vi.mock('vue-chartjs', () => ({
  Bar: { props: ['ariaLabel'], template: '<canvas role="img" :aria-label="ariaLabel" data-kind="bar" />' },
  Line: { props: ['ariaLabel', 'data'], template: '<canvas role="img" :aria-label="ariaLabel" data-kind="line" />' },
}));

function mountChart(props: Partial<InstanceType<typeof MetricChart>['$props']> = {}) {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  return mount(MetricChart, {
    props: {
      title: 'Average duration',
      labels: ['a', 'b', 'c'],
      values: [120, null, 60],
      unit: 'seconds',
      seriesLabel: 'Duration',
      categoryLabel: 'Repository',
      ...props,
    },
    global: { plugins: [i18n] },
  });
}

describe('metricChart', () => {
  it('names the chart and summarises it for assistive technology', () => {
    expect(mountChart().find('canvas').attributes('aria-label')).toBe(
      'Average duration. 2 entries. Highest: a, 2m. Lowest: c, 1m.',
    );
  });

  it('switches to a table holding every value', async () => {
    const wrapper = mountChart();
    await wrapper.find('button').trigger('click');
    expect(wrapper.find('canvas').exists()).toBe(false);
    const cells = wrapper.findAll('tbody tr').map((row) => row.findAll('td').map((cell) => cell.text()));
    expect(cells).toEqual([
      ['a', '2m'],
      ['b', 'No finished runs'],
      ['c', '1m'],
    ]);
    expect(wrapper.find('button').attributes('aria-pressed')).toBe('true');
  });

  it('sizes horizontal bars to their rows', () => {
    const wrapper = mountChart({ orientation: 'horizontal', labels: ['a'], values: [1] });
    expect(wrapper.find('[data-testid="metric-chart"]').attributes('style')).toContain('height: 46px');
  });

  it('draws a line when asked', () => {
    const chart = mountChart({ type: 'line' });
    expect(chart.find('canvas').attributes('data-kind')).toBe('line');
    expect(chart.findComponent(Line).props('data').datasets[0]).toMatchObject({
      tension: 0,
      cubicInterpolationMode: 'default',
      pointRadius: 3,
      spanGaps: false,
    });
  });
});
