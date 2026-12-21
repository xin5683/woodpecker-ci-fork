import { describe, expect, it } from 'vitest';
import { computed, nextTick } from 'vue';

import {
  buildChartOptions,
  buildSeriesData,
  chartSummary,
  formatMetricValue,
  maxOf,
  truncateLabel,
} from './useMetricsCharts';

function setToken(name: string, value: string) {
  document.documentElement.style.setProperty(name, value);
}

describe('chart theming', () => {
  it('uses the theme series colour and never a status colour', () => {
    setToken('--chart-1', 'rgb(1, 2, 3)');
    const { datasets } = buildSeriesData(['a'], [1], { label: 'count' });
    expect(datasets[0].backgroundColor).toBe('rgb(1, 2, 3)');
  });

  it('sets the theme font on the axes and the tooltip', () => {
    setToken('--font-sans', 'Geist');
    const options = buildChartOptions({ unit: 'count', maxValue: 10 });
    expect((options.scales.x.ticks as { font: { family: string } }).font.family).toBe('Geist');
    expect((options.scales.y.ticks as { font: { family: string } }).font.family).toBe('Geist');
    expect(options.plugins.tooltip.bodyFont.family).toBe('Geist');
  });

  it('recomputes when the theme rewrites the root element', async () => {
    setToken('--chart-1', 'rgb(1, 2, 3)');
    setToken('--border', 'rgb(0, 0, 0)');
    const data = computed(() => buildSeriesData(['a'], [1], { label: 'count' }));
    const options = computed(() => buildChartOptions({ unit: 'count', maxValue: 10 }));
    expect(data.value.datasets[0].borderColor).toBe('rgb(1, 2, 3)');
    expect(options.value.scales.y.grid).toEqual({ color: 'rgb(0, 0, 0)' });

    setToken('--chart-1', 'rgb(4, 5, 6)');
    setToken('--border', 'rgb(9, 9, 9)');
    await nextTick();
    await Promise.resolve();

    expect(data.value.datasets[0].borderColor).toBe('rgb(4, 5, 6)');
    expect(options.value.scales.y.grid).toEqual({ color: 'rgb(9, 9, 9)' });
  });
});

describe('buildChartOptions', () => {
  it('hides the value axis when each bar carries its value', () => {
    const options = buildChartOptions({
      unit: 'count',
      maxValue: 10,
      orientation: 'horizontal',
      directLabels: true,
    });
    expect((options.scales.x as { display: boolean }).display).toBe(false);
    expect(options.plugins.barValueLabels.enabled).toBe(true);
  });

  it('keeps the value axis otherwise', () => {
    const options = buildChartOptions({ unit: 'seconds', maxValue: 600 });
    expect((options.scales.y as { display: boolean }).display).toBe(true);
    expect(options.plugins.barValueLabels.enabled).toBe(false);
  });
});

describe('chartSummary', () => {
  it('names the extremes and skips gaps', () => {
    expect(chartSummary(['a', 'b', 'c'], [120, null, 60], 'seconds')).toEqual({
      count: 2,
      highest: 'a',
      highestValue: '2m',
      lowest: 'c',
      lowestValue: '1m',
    });
  });

  it('has nothing to say about empty data', () => {
    expect(chartSummary([], [], 'count')).toBeUndefined();
    expect(chartSummary(['a'], [null], 'count')).toBeUndefined();
  });
});

describe('truncateLabel', () => {
  it.each([
    ['short/name', 800, 'short/name'],
    ['acme-platform/api-gateway', 800, 'acme-platform/api-gateway'],
    ['acme-platform/api-gateway', 300, '…/api-gateway'],
    ['acme-platform/notification-worker-long', 300, '…/notification-wo…'],
    ['a-very-long-agent-name-without-a-slash', 300, 'a-very-long-agent…'],
  ])('shortens %s at width %s', (label, width, expected) => {
    expect(truncateLabel(label, width)).toBe(expected);
  });
});

describe('helpers', () => {
  it('formats by unit', () => {
    expect(formatMetricValue(90, 'seconds')).toBe('1m 30s');
    expect(formatMetricValue(1200, 'count')).toBe((1200).toLocaleString());
  });

  it('ignores gaps when finding the largest value', () => {
    expect(maxOf([1, null, 3])).toBe(3);
    expect(maxOf([])).toBe(0);
  });
});
