<template>
  <div class="grid items-start gap-4 lg:grid-cols-2">
    <template v-if="failed">
      <Card class="lg:col-span-2">
        <CardContent class="text-sm text-muted-foreground">{{ $t('metrics.health.trend_failed') }}</CardContent>
      </Card>
    </template>
    <template v-else-if="hasRuns">
      <MetricChart
        :title="titles.pipelines"
        :labels="labels"
        :values="pipelineSeries.map((point) => point.value)"
        unit="count"
        :series-label="$t('metrics.health.pipelines')"
        :category-label="$t('metrics.chart.period')"
      />
      <MetricChart
        :title="titles.duration"
        type="line"
        :labels="labels"
        :values="durationValues"
        unit="seconds"
        :series-label="$t('metrics.health.avg_duration')"
        :category-label="$t('metrics.chart.period')"
      />
    </template>
    <Card v-else class="lg:col-span-2">
      <CardContent class="text-sm text-muted-foreground">{{ $t('metrics.health.no_runs') }}</CardContent>
    </Card>
  </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import { fillDailyGaps, periodLabel } from '~/components/metrics/metrics-health';
import MetricChart from '~/components/metrics/MetricChart.vue';
import { Card, CardContent } from '~/components/ui/card';
import type { MetricBucket, MetricPoint, MetricsTimeFilter } from '~/lib/api/types';

const props = defineProps<{
  pipelines: MetricPoint[];
  durations: MetricPoint[];
  bucket: MetricBucket;
  range: MetricsTimeFilter;
  failed?: boolean;
}>();

const { t, locale } = useI18n();

const hasRuns = computed(() => props.pipelines.length > 0);

const pipelineSeries = computed(() =>
  props.bucket === 'day'
    ? fillDailyGaps(props.pipelines, props.range, 0)
    : props.pipelines.map(({ key, value }) => ({ key, value })),
);

const labels = computed(() => pipelineSeries.value.map((point) => periodLabel(point.key, locale.value)));

const durationValues = computed(() => {
  const known = new Map(props.durations.map((point) => [point.key, point.value]));
  return pipelineSeries.value.map((point) => known.get(point.key) ?? null);
});

const titles = computed(() => {
  if (props.bucket === 'day') {
    return { pipelines: t('metrics.health.pipelines_per_day'), duration: t('metrics.health.duration_per_day') };
  }
  if (props.bucket === 'week') {
    return { pipelines: t('metrics.health.pipelines_per_week'), duration: t('metrics.health.duration_per_week') };
  }
  return { pipelines: t('metrics.health.pipelines_per_month'), duration: t('metrics.health.duration_per_month') };
});
</script>
