<template>
  <section v-if="history" class="rounded-md border bg-card px-3 py-2" data-testid="queue-backlog">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <h2 class="text-sm font-medium">{{ $t('admin.settings.queue.backlog.title') }}</h2>
      <p class="text-sm text-muted-foreground tabular-nums">{{ headline }}</p>
      <div class="ml-auto flex items-center gap-1" role="group" :aria-label="$t('admin.settings.queue.backlog.period')">
        <Button
          v-for="range in ranges"
          :key="range.hours"
          :variant="range.hours === hours ? 'secondary' : 'ghost'"
          size="sm"
          class="h-7 px-2 text-xs max-md:h-9 max-md:min-w-11"
          :aria-pressed="range.hours === hours"
          @click="hours = range.hours"
        >
          {{ range.label }}
        </Button>
      </div>
    </div>
    <div v-if="peak > 0" class="mt-1 h-24">
      <Line :data="chartData" :options="chartOptions" :aria-label="summary" role="img" />
    </div>
  </section>
</template>

<script lang="ts" setup>
import { useDocumentVisibility, useTimeoutPoll } from '@vueuse/core';
import { CategoryScale, Chart as ChartJS, Filler, LinearScale, LineElement, PointElement, Tooltip } from 'chart.js';
import type { ChartData, ChartOptions, TooltipItem } from 'chart.js';
import { computed, onBeforeUnmount, onMounted, shallowRef, ref, watch } from 'vue';
import { Line } from 'vue-chartjs';
import { useI18n } from 'vue-i18n';

import { Button } from '~/components/ui/button';
import useApiClient from '~/compositions/useApiClient';
import { getCSSVar } from '~/compositions/useMetricsCharts';
import { useTheme } from '~/compositions/useTheme';
import type { QueueHistory } from '~/lib/api/types';

ChartJS.register(CategoryScale, LinearScale, LineElement, PointElement, Filler, Tooltip);

// The server records one sample a minute.
const REFRESH_INTERVAL_MS = 60_000;

const apiClient = useApiClient();
const { t, locale } = useI18n();
const { theme } = useTheme();
const visibility = useDocumentVisibility();

const ranges = computed(() => [
  { hours: 6, label: t('admin.settings.queue.backlog.hours_6') },
  { hours: 24, label: t('admin.settings.queue.backlog.hours_24') },
  { hours: 72, label: t('admin.settings.queue.backlog.hours_72') },
]);

const hours = ref(24);
const history = shallowRef<QueueHistory>();
let generation = 0;

// The chart adds to the page, so a failure leaves it out rather than getting in the way.
async function load() {
  generation += 1;
  const current = generation;
  try {
    const result = await apiClient.getQueueHistory(hours.value, { silent: true });
    if (current === generation) history.value = result;
  } catch {
    if (current === generation) history.value = undefined;
  }
}

const poll = useTimeoutPoll(load, REFRESH_INTERVAL_MS, { immediate: false });

let unmounted = false;
onBeforeUnmount(() => {
  unmounted = true;
});

onMounted(async () => {
  await load();
  if (!unmounted && visibility.value !== 'hidden') poll.resume();
});

watch(hours, load);
watch(visibility, (state) => {
  if (state === 'visible') {
    load();
    poll.resume();
  } else {
    poll.pause();
  }
});

const points = computed(() => history.value?.points ?? []);
const recorded = computed(() => points.value.flatMap((point) => point.queued ?? []));
const peak = computed(() => Math.max(0, ...recorded.value));

const headline = computed(() => {
  if (recorded.value.length === 0) return t('admin.settings.queue.backlog.no_history');
  if (peak.value === 0) return t('admin.settings.queue.backlog.empty');
  return t('admin.settings.queue.backlog.peak', { count: peak.value });
});

const summary = computed(() =>
  t('admin.settings.queue.backlog.summary', {
    count: peak.value,
    now: recorded.value.at(-1) ?? 0,
  }),
);

function axisLabel(time: number): string {
  const date = new Date(time * 1000);
  return hours.value > 24
    ? date.toLocaleDateString(locale.value, { weekday: 'short', hour: '2-digit' })
    : date.toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit' });
}

// One series, in the colour validated for the charts of the build cache on each surface.
const seriesColor = computed(() => (theme.value === 'dark' ? '#0e94b5' : '#0891b2'));

const chartData = computed<ChartData<'line'>>(() => ({
  labels: points.value.map((point) => axisLabel(point.time)),
  datasets: [
    {
      label: t('admin.settings.queue.backlog.title'),
      data: points.value.map((point) => point.queued),
      borderColor: seriesColor.value,
      backgroundColor: `${seriesColor.value}33`,
      borderWidth: 2,
      // A step without a neighbour has no line to draw, so it needs a dot to show up at all.
      pointRadius: (context) => {
        const values = points.value;
        const i = context.dataIndex;
        const isolated = (values[i - 1]?.queued ?? null) === null && (values[i + 1]?.queued ?? null) === null;
        return isolated ? 3 : 0;
      },
      pointHoverRadius: 4,
      pointHitRadius: 12,
      stepped: 'middle',
      // A gap means the server did not run, which is not the same as an empty queue.
      spanGaps: false,
      fill: 'origin',
    },
  ],
}));

const chartOptions = computed<ChartOptions<'line'>>(() => {
  const muted = getCSSVar('--muted-foreground') || '#9ca3af';
  return {
    responsive: true,
    maintainAspectRatio: false,
    animation: false,
    layout: { padding: { top: 4 } },
    interaction: { mode: 'index', intersect: false },
    plugins: {
      legend: { display: false },
      tooltip: {
        displayColors: false,
        callbacks: {
          title: (items: TooltipItem<'line'>[]) => {
            const point = points.value[items[0]?.dataIndex ?? 0];
            return point ? new Date(point.time * 1000).toLocaleString(locale.value) : '';
          },
          label: (item: TooltipItem<'line'>) =>
            t('admin.settings.queue.backlog.tooltip', { count: Number(item.parsed.y) }),
        },
      },
    },
    scales: {
      x: {
        grid: { display: false },
        border: { display: false },
        ticks: {
          color: muted,
          align: 'inner',
          maxRotation: 0,
          autoSkipPadding: 32,
          maxTicksLimit: 6,
          font: { size: 10 },
        },
      },
      y: { display: false, beginAtZero: true, suggestedMax: 1 },
    },
  };
});
</script>
