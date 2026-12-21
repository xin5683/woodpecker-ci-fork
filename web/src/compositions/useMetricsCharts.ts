// Copyright 2026 Crow Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Shared chart helpers for the metrics dashboard and the chart builder. Keeping
// them here means the fixed charts (AdminMetricsCharts.vue) and the dynamic
// ChartBuilder.vue render identically and share the "nice duration axis" fix.

import type { Chart, Plugin, TooltipItem } from 'chart.js';
import { ref } from 'vue';

export type MetricChartUnit = 'count' | 'seconds';
export type MetricChartOrientation = 'vertical' | 'horizontal';

// Ascending ladder of "nice" durations (seconds) used to snap value-axis ticks
// to round intervals (15s, 1m, 5m, 1h, 1d, 1w, …) instead of arbitrary numbers.
const DURATION_STEP_LADDER = [
  15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400, 172800, 604800,
];
const SECONDS_PER_DAY = 86400;

const FONT_FALLBACK = 'system-ui, sans-serif';
const LABEL_FONT_SIZE = 12;
const MAX_LABEL_CHARS = 32;
const MAX_LABEL_CHARS_NARROW = 18;
const NARROW_CHART_WIDTH = 480;

const themeRevision = ref(0);
let themeObserver: MutationObserver | undefined;

// Theme switches rewrite the root element's class and inline custom properties, which
// reactivity cannot see. Counting those writes is what lets chart options recompute.
function trackTheme() {
  if (!themeObserver && typeof MutationObserver !== 'undefined') {
    themeObserver = new MutationObserver(() => {
      themeRevision.value += 1;
    });
    themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class', 'style', 'data-theme'],
    });
  }
  return themeRevision.value;
}

// getCSSVar reads a CSS custom property from the document root. Used inside a computed,
// it makes that computed follow the active theme.
export function getCSSVar(name: string): string {
  trackTheme();
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

// formatDuration renders a seconds value as a compact human string (e.g. "1h 23m").
export function formatDuration(seconds: number): string {
  if (!seconds || seconds === 0) return '0s';

  const absSecs = Math.abs(seconds);

  if (absSecs >= SECONDS_PER_DAY) {
    const days = Math.floor(absSecs / SECONDS_PER_DAY);
    const hours = Math.floor((absSecs % SECONDS_PER_DAY) / 3600);
    return hours > 0 ? `${days}d ${hours}h` : `${days}d`;
  }
  if (absSecs >= 3600) {
    const hours = Math.floor(absSecs / 3600);
    const minutes = Math.floor((absSecs % 3600) / 60);
    return minutes > 0 ? `${hours}h ${minutes}m` : `${hours}h`;
  }
  if (absSecs >= 60) {
    const minutes = Math.floor(absSecs / 60);
    const secs = Math.floor(absSecs % 60);
    return secs > 0 ? `${minutes}m ${secs}s` : `${minutes}m`;
  }
  return `${Math.floor(absSecs)}s`;
}

// niceDurationStep picks a round tick interval (seconds) so a value axis up to
// maxSeconds shows about targetTicks gridlines on human-friendly boundaries.
export function niceDurationStep(maxSeconds: number, targetTicks = 6): number {
  if (maxSeconds <= 0) return 60;
  const step = DURATION_STEP_LADDER.find((candidate) => maxSeconds / candidate <= targetTicks);
  if (step !== undefined) return step;
  // Above the ladder: round up to a whole number of days.
  return Math.ceil(maxSeconds / (targetTicks * SECONDS_PER_DAY)) * SECONDS_PER_DAY;
}

export interface ChartOptionsConfig {
  unit: MetricChartUnit;
  maxValue: number;
  orientation?: MetricChartOrientation;
  // Print each value on its bar and drop the value axis, which then says nothing more.
  directLabels?: boolean;
}

function themeColors() {
  return {
    border: getCSSVar('--border') || '#434858',
    muted: getCSSVar('--muted-foreground') || '#9ca3af',
    popover: getCSSVar('--popover') || '#2d313d',
    foreground: getCSSVar('--foreground') || '#ffffff',
    font: getCSSVar('--font-sans') || FONT_FALLBACK,
  };
}

// One series colour for every count and duration. Green and red stay free to mean pass and fail.
export function seriesColor() {
  return getCSSVar('--chart-1') || getCSSVar('--primary') || '#2dd4bf';
}

export function formatMetricValue(value: number, unit: MetricChartUnit) {
  return unit === 'seconds' ? formatDuration(value) : value.toLocaleString();
}

export function truncateLabel(label: string, width: number) {
  const limit = width < NARROW_CHART_WIDTH ? MAX_LABEL_CHARS_NARROW : MAX_LABEL_CHARS;
  if (label.length <= limit) return label;
  // Repositories of one owner differ only after the slash.
  const name = label.includes('/') ? `…/${label.split('/').at(-1)}` : label;
  return name.length > limit ? `${name.slice(0, limit - 1)}…` : name;
}

function valueAxis(unit: MetricChartUnit, maxValue: number, hidden: boolean) {
  const { border, muted, font } = themeColors();
  const axis: Record<string, unknown> = {
    display: !hidden,
    beginAtZero: true,
    grid: { color: border },
    border: { display: false },
  };

  if (unit === 'seconds') {
    const step = niceDurationStep(maxValue);
    axis.ticks = {
      color: muted,
      font: { family: font },
      stepSize: step,
      callback: (value: number | string) => formatDuration(Number(value)),
    };
    if (maxValue > 0) {
      axis.max = Math.ceil(maxValue / step) * step;
    }
  } else {
    axis.ticks = {
      color: muted,
      font: { family: font },
      precision: 0,
      maxTicksLimit: 6,
      callback: (value: number | string) => Number(value).toLocaleString(),
    };
  }
  return axis;
}

function categoryAxis(horizontal: boolean) {
  const { border, muted, font } = themeColors();
  return {
    grid: { display: false, color: border },
    border: { color: border },
    ticks: {
      color: muted,
      font: { family: font },
      autoSkip: !horizontal,
      maxRotation: 0,
      callback(this: { chart: Chart; getLabelForValue: (value: number) => string }, value: number | string) {
        return truncateLabel(this.getLabelForValue(Number(value)), this.chart.width);
      },
    },
  };
}

function tooltip(unit: MetricChartUnit, horizontal: boolean) {
  const { border, popover, foreground, font } = themeColors();
  return {
    backgroundColor: popover,
    titleColor: foreground,
    bodyColor: foreground,
    titleFont: { family: font },
    bodyFont: { family: font },
    borderColor: border,
    borderWidth: 1,
    padding: 12,
    displayColors: false,
    callbacks: {
      label: (context: TooltipItem<'bar' | 'line'>) => {
        const label = context.dataset.label ?? '';
        const parsed = context.parsed as { x: number; y: number };
        const value = horizontal ? parsed.x : parsed.y;
        return `${label}: ${formatMetricValue(value, unit)}`;
      },
    },
  };
}

interface BarValueLabelOptions {
  enabled?: boolean;
  unit: MetricChartUnit;
  color: string;
  font: string;
}

// Writes each bar's value at its end, in text colour rather than the series colour.
export const barValueLabels: Plugin<'bar'> = {
  id: 'barValueLabels',
  afterDatasetsDraw(chart, _args, pluginOptions) {
    const { enabled, unit, color, font } = pluginOptions as unknown as BarValueLabelOptions;
    if (!enabled) return;
    const horizontal = chart.options.indexAxis === 'y';
    const { ctx } = chart;
    const data = chart.data.datasets[0]?.data ?? [];
    ctx.save();
    ctx.fillStyle = color;
    ctx.font = `${LABEL_FONT_SIZE}px ${font}`;
    ctx.textAlign = horizontal ? 'left' : 'center';
    ctx.textBaseline = horizontal ? 'middle' : 'bottom';
    chart.getDatasetMeta(0).data.forEach((bar, index) => {
      const value = data[index];
      if (typeof value !== 'number') return;
      const text = formatMetricValue(value, unit);
      ctx.fillText(text, bar.x + (horizontal ? 6 : 0), bar.y - (horizontal ? 0 : 4));
    });
    ctx.restore();
  },
};

// buildChartOptions returns Chart.js options with Crow theming and, for duration
// axes, round tick steps. Chart data stays in raw seconds so tooltips stay exact;
// only the tick *formatting* changes — this replaces the old `(v/60).toFixed(1)`
// that produced axis labels like 23.3 and 233333.3.
export function buildChartOptions(config: ChartOptionsConfig) {
  const { unit, maxValue, orientation = 'vertical', directLabels = false } = config;
  const horizontal = orientation === 'horizontal';
  const { foreground, font } = themeColors();
  const value = valueAxis(unit, maxValue, directLabels);
  const category = categoryAxis(horizontal);

  return {
    responsive: true,
    maintainAspectRatio: false,
    indexAxis: horizontal ? ('y' as const) : ('x' as const),
    interaction: { mode: 'index' as const, intersect: false, axis: horizontal ? ('y' as const) : ('x' as const) },
    layout: { padding: directLabels ? (horizontal ? { right: 64 } : { top: 20 }) : 0 },
    plugins: {
      legend: { display: false },
      tooltip: tooltip(unit, horizontal),
      barValueLabels: { enabled: directLabels, unit, color: foreground, font },
    },
    scales: horizontal ? { x: value, y: category } : { x: category, y: value },
  };
}

export interface SeriesDataOptions {
  label: string;
  type?: 'bar' | 'line';
}

// buildSeriesData maps labels + values into a single-dataset Chart.js structure.
// A null value is a gap: a period without any run to measure.
export function buildSeriesData(labels: string[], values: (number | null)[], options: SeriesDataOptions) {
  const color = seriesColor();
  const isLine = options.type === 'line';
  return {
    labels,
    datasets: [
      {
        label: options.label,
        data: values,
        backgroundColor: color,
        borderColor: color,
        borderWidth: isLine ? 2 : 0,
        borderRadius: isLine ? 0 : 4,
        maxBarThickness: 20,
        cubicInterpolationMode: 'monotone' as const,
        pointRadius: isLine ? 0 : undefined,
        pointHoverRadius: isLine ? 4 : undefined,
        spanGaps: isLine,
        fill: false,
      },
    ],
  };
}

// The figures a screen reader gets in place of the chart's shape.
export function chartSummary(labels: string[], values: (number | null)[], unit: MetricChartUnit) {
  const measured = labels.flatMap((label, index) => {
    const value = values[index];
    return value === null || value === undefined ? [] : [{ label, value }];
  });
  if (measured.length === 0) return undefined;
  const highest = measured.reduce((best, point) => (point.value > best.value ? point : best));
  const lowest = measured.reduce((best, point) => (point.value < best.value ? point : best));
  return {
    count: measured.length,
    highest: highest.label,
    highestValue: formatMetricValue(highest.value, unit),
    lowest: lowest.label,
    lowestValue: formatMetricValue(lowest.value, unit),
  };
}

// maxOf returns the largest value in the list (0 when empty), for axis scaling.
export function maxOf(values: (number | null)[]): number {
  return values.reduce<number>((max, v) => (v !== null && v > max ? v : max), 0);
}
