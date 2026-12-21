<template>
  <Card>
    <CardHeader class="flex-row items-center justify-between gap-2 space-y-0">
      <CardTitle class="min-w-0 text-base">{{ title }}</CardTitle>
      <Button
        variant="ghost"
        size="sm"
        class="shrink-0 text-muted-foreground"
        :aria-pressed="asTable"
        @click="asTable = !asTable"
      >
        {{ asTable ? $t('metrics.chart.view_chart') : $t('metrics.chart.view_table') }}
      </Button>
    </CardHeader>
    <CardContent>
      <div v-if="asTable" class="max-h-96 overflow-y-auto">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{{ categoryLabel }}</TableHead>
              <TableHead class="text-right">{{ seriesLabel }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="row in rows" :key="row.label">
              <TableCell class="break-all">{{ row.label }}</TableCell>
              <TableCell class="whitespace-nowrap text-right tabular-nums">{{ row.value }}</TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
      <div v-else data-testid="metric-chart" :style="{ height: `${height}px` }">
        <component
          :is="type === 'line' ? Line : Bar"
          :key="type"
          :data="chartData"
          :options="chartOptions"
          :plugins="type === 'bar' ? [barValueLabels] : []"
          :aria-label="summary"
        />
      </div>
    </CardContent>
  </Card>
</template>

<script lang="ts" setup>
import { BarElement, CategoryScale, Chart as ChartJS, LinearScale, LineElement, PointElement, Tooltip } from 'chart.js';
import { computed, ref } from 'vue';
import { Bar, Line } from 'vue-chartjs';
import { useI18n } from 'vue-i18n';

import { Button } from '~/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '~/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '~/components/ui/table';
import {
  barValueLabels,
  buildChartOptions,
  buildSeriesData,
  chartSummary,
  formatMetricValue,
  maxOf,
} from '~/compositions/useMetricsCharts';
import type { MetricChartOrientation, MetricChartUnit } from '~/compositions/useMetricsCharts';

const props = withDefaults(
  defineProps<{
    title: string;
    labels: string[];
    values: (number | null)[];
    unit: MetricChartUnit;
    seriesLabel: string;
    categoryLabel: string;
    type?: 'bar' | 'line';
    orientation?: MetricChartOrientation;
  }>(),
  { type: 'bar', orientation: 'vertical' },
);

ChartJS.register(CategoryScale, LinearScale, BarElement, LineElement, PointElement, Tooltip);

const ROW_HEIGHT = 30;
const CHART_PADDING = 16;
const TIME_CHART_HEIGHT = 208;
const MAX_LABELLED_COLUMNS = 12;

const { t } = useI18n();
const asTable = ref(false);

const horizontal = computed(() => props.orientation === 'horizontal');
const directLabels = computed(
  () => props.type === 'bar' && (horizontal.value || props.labels.length <= MAX_LABELLED_COLUMNS),
);

const height = computed(() =>
  horizontal.value ? props.labels.length * ROW_HEIGHT + CHART_PADDING : TIME_CHART_HEIGHT,
);

const chartData = computed(() => {
  const data = buildSeriesData(props.labels, props.values, { label: props.seriesLabel, type: props.type });
  return {
    ...data,
    datasets: data.datasets.map((dataset) => ({
      ...dataset,
      cubicInterpolationMode: 'default' as const,
      tension: 0,
      pointRadius: props.type === 'line' ? 3 : undefined,
      spanGaps: false,
    })),
  };
});

const chartOptions = computed(() =>
  buildChartOptions({
    unit: props.unit,
    orientation: props.orientation,
    maxValue: maxOf(props.values),
    directLabels: directLabels.value,
  }),
);

const rows = computed(() =>
  props.labels.map((label, index) => {
    const value = props.values[index];
    return { label, value: value === null ? t('metrics.chart.no_runs') : formatMetricValue(value, props.unit) };
  }),
);

const summary = computed(() => {
  const facts = chartSummary(props.labels, props.values, props.unit);
  if (!facts) return t('metrics.chart.summary_empty', { title: props.title });
  return t('metrics.chart.summary', { title: props.title, ...facts });
});
</script>
