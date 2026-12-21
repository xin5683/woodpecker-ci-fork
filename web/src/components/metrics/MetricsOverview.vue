<template>
  <div class="flex flex-col gap-4">
    <div class="grid grid-cols-2 gap-3 max-lg:order-first sm:gap-4 xl:grid-cols-4" data-testid="metrics-health">
      <MetricsHealthTile
        :label="$t('metrics.health.pipelines')"
        :value="totals.pipelines.toLocaleString()"
        :detail="perDay"
        :current="totals.pipelines"
        :previous="previousTotals?.pipelines"
      />
      <MetricsHealthTile
        :label="$t('metrics.health.avg_duration')"
        :value="formatDuration(metrics.avg_build_time || 0)"
        :current="metrics.avg_build_time"
        :previous="previousTotals?.pipelines ? previous?.avg_build_time : undefined"
      />
      <MetricsHealthTile
        :label="$t('metrics.health.total_build_time')"
        :value="formatDuration(totals.buildTime)"
        :current="totals.buildTime"
        :previous="previousTotals?.pipelines ? previousTotals.buildTime : undefined"
      />
      <MetricsHealthTile
        :label="$t('metrics.health.failing_now')"
        :value="failing.length"
        :value-class="failing.length > 0 ? 'text-destructive' : undefined"
        :detail="
          instanceWide
            ? $t('metrics.health.failing_of_yours', { count: reposWithRuns })
            : $t('metrics.health.failing_of', { count: reposWithRuns })
        "
      />
    </div>

    <MetricsTrends
      :pipelines="pipelineTrend"
      :durations="durationTrend"
      :bucket="bucket"
      :range="range"
      :failed="trendFailed"
    />

    <!-- In one column the failures follow the tile counting them, ahead of the charts. -->
    <div class="max-lg:contents lg:grid lg:items-start lg:gap-4 lg:grid-cols-2">
      <Card data-testid="metrics-failing-card" :class="{ 'max-lg:order-first': failing.length > 0 }">
        <CardHeader>
          <CardTitle class="text-base">{{ $t('metrics.health.failing_title') }}</CardTitle>
          <CardDescription>{{ $t('metrics.health.failing_desc') }}</CardDescription>
        </CardHeader>
        <CardContent>
          <ul v-if="failing.length > 0" class="space-y-3" data-testid="metrics-failing">
            <li v-for="repo in failing.slice(0, LIST_LENGTH)" :key="repo.id">
              <RouterLink
                :to="{
                  name: 'repo-pipeline',
                  params: { repoId: repo.id, pipelineId: repo.last_pipeline?.number },
                }"
                class="flex min-w-0 items-center gap-2 hover:underline"
              >
                <PipelineStatusIcon :status="repo.last_pipeline!.status" class="size-5 shrink-0" />
                <span class="min-w-0 flex-1">
                  <span class="block truncate font-medium">{{ repo.full_name }}</span>
                  <span class="block truncate text-sm text-muted-foreground">
                    {{
                      $t('metrics.health.failing_row', {
                        number: repo.last_pipeline?.number,
                        age: timeAgo((repo.last_pipeline?.created ?? 0) * 1000),
                      })
                    }}
                  </span>
                </span>
              </RouterLink>
            </li>
          </ul>
          <p v-else class="text-sm text-muted-foreground">{{ $t('metrics.health.failing_none') }}</p>
        </CardContent>
      </Card>

      <Card v-if="slowestRepos.length > 0">
        <CardHeader>
          <CardTitle class="text-base">{{ $t('metrics.health.slowest_repos') }}</CardTitle>
        </CardHeader>
        <CardContent>
          <ul class="space-y-3" data-testid="metrics-slowest">
            <li v-for="repo in slowestRepos" :key="repo.repo_id" class="flex items-baseline justify-between gap-4">
              <span class="min-w-0">
                <span class="block truncate font-medium">{{ repo.repo_full_name }}</span>
                <span class="block text-sm text-muted-foreground">
                  {{ $t('metrics.health.pipeline_count', { count: repo.pipeline_count }) }}
                </span>
              </span>
              <span class="shrink-0 tabular-nums">{{ formatDuration(repo.avg_build_time) }}</span>
            </li>
          </ul>
        </CardContent>
      </Card>

      <Card v-if="busiestRepos.length > 0">
        <CardHeader>
          <CardTitle class="text-base">{{ $t('metrics.health.busiest_repos') }}</CardTitle>
        </CardHeader>
        <CardContent>
          <ul class="space-y-3">
            <li v-for="repo in busiestRepos" :key="repo.repo_id" class="flex items-baseline justify-between gap-4">
              <span class="min-w-0">
                <span class="block truncate font-medium">{{ repo.repo_full_name }}</span>
                <span class="block text-sm text-muted-foreground">
                  {{ $t('metrics.avg_time') }} {{ formatDuration(repo.avg_build_time) }}
                  <span class="ml-3">{{ $t('metrics.total_time') }} {{ formatDuration(repo.total_build_time) }}</span>
                </span>
              </span>
              <span class="shrink-0 tabular-nums">{{ repo.pipeline_count.toLocaleString() }}</span>
            </li>
          </ul>
        </CardContent>
      </Card>

      <Card v-if="topOrgs.length > 0">
        <CardHeader>
          <CardTitle class="text-base">{{ $t('metrics.top_orgs') }}</CardTitle>
        </CardHeader>
        <CardContent>
          <ul class="space-y-3">
            <li v-for="org in topOrgs" :key="org.org_id" class="flex items-baseline justify-between gap-4">
              <span class="min-w-0">
                <span class="flex items-center gap-2">
                  <span class="truncate font-medium">{{ org.org_name }}</span>
                  <Badge :label="$t('metrics.repos')" :value="org.repo_count.toString()" />
                </span>
                <span class="block text-sm text-muted-foreground">
                  {{ $t('metrics.avg_time') }} {{ formatDuration(org.avg_build_time) }}
                  <span class="ml-3">{{ $t('metrics.total_time') }} {{ formatDuration(org.total_build_time) }}</span>
                </span>
              </span>
              <span class="shrink-0 tabular-nums">{{ org.pipeline_count.toLocaleString() }}</span>
            </li>
          </ul>
        </CardContent>
      </Card>

      <Card v-if="topAgents.length > 0" class="lg:col-span-2">
        <CardHeader>
          <CardTitle class="text-base">{{ $t('metrics.top_agents') }}</CardTitle>
        </CardHeader>
        <CardContent>
          <ul class="space-y-2">
            <li
              v-for="agent in topAgents"
              :key="agent.agent_id"
              class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1"
            >
              <span class="flex min-w-0 flex-wrap items-center gap-2">
                <span class="font-medium">{{ agent.agent_name }}</span>
                <Badge v-if="agent.platform" :label="$t('metrics.platform')" :value="agent.platform" />
                <Badge v-if="agent.backend" :label="$t('metrics.backend')" :value="agent.backend" />
              </span>
              <span class="whitespace-nowrap tabular-nums">
                {{ $t('metrics.health.workflow_count', { count: agent.workflow_count }) }}
              </span>
            </li>
          </ul>
        </CardContent>
      </Card>
    </div>

    <dl
      class="flex flex-wrap gap-x-8 gap-y-2 border-t pt-4 text-sm text-muted-foreground"
      data-testid="metrics-lifetime"
    >
      <div v-for="fact in lifetimeFacts" :key="fact.label" class="flex items-baseline gap-2">
        <dt>{{ fact.label }}</dt>
        <dd class="font-medium tabular-nums text-foreground">{{ fact.value }}</dd>
      </div>
    </dl>
  </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import Badge from '~/components/atomic/Badge.vue';
import { failingRepos, periodTotals, rangeDays } from '~/components/metrics/metrics-health';
import MetricsHealthTile from '~/components/metrics/MetricsHealthTile.vue';
import MetricsTrends from '~/components/metrics/MetricsTrends.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '~/components/ui/card';
import { useDate } from '~/compositions/useDate';
import { formatDuration } from '~/compositions/useMetricsCharts';
import type { MetricBucket, MetricPoint, Metrics, MetricsTimeFilter, Repo } from '~/lib/api/types';

const props = defineProps<{
  metrics: Metrics;
  previous?: Metrics;
  pipelineTrend: MetricPoint[];
  durationTrend: MetricPoint[];
  trendFailed?: boolean;
  bucket: MetricBucket;
  range: MetricsTimeFilter;
  repos: Repo[];
  instanceWide?: boolean;
}>();

const LIST_LENGTH = 5;

const { t } = useI18n();
const { timeAgo } = useDate();

const totals = computed(() => periodTotals(props.metrics));
const previousTotals = computed(() => (props.previous ? periodTotals(props.previous) : undefined));

const perDay = computed(() => {
  const days = rangeDays(props.range);
  if (!days) return undefined;
  return t('metrics.health.per_day', { count: (totals.value.pipelines / days).toFixed(1) });
});

const failing = computed(() => failingRepos(props.repos));
const reposWithRuns = computed(() => props.repos.filter((repo) => repo.last_pipeline).length);

const repoDetails = computed(() => props.metrics.repo_details ?? []);

const slowestRepos = computed(() =>
  repoDetails.value
    .filter((repo) => repo.avg_build_time > 0)
    .toSorted((a, b) => b.avg_build_time - a.avg_build_time)
    .slice(0, LIST_LENGTH),
);

const busiestRepos = computed(() =>
  repoDetails.value.toSorted((a, b) => (b.pipeline_count || 0) - (a.pipeline_count || 0)).slice(0, LIST_LENGTH),
);

const topOrgs = computed(() =>
  (props.metrics.org_details ?? [])
    .toSorted((a, b) => (b.pipeline_count || 0) - (a.pipeline_count || 0))
    .slice(0, LIST_LENGTH),
);

const topAgents = computed(() =>
  (props.metrics.agent_details ?? [])
    .toSorted((a, b) => (b.workflow_count || 0) - (a.workflow_count || 0))
    .slice(0, LIST_LENGTH),
);

const lifetimeFacts = computed(() => [
  { label: t('metrics.total_repos'), value: props.metrics.total_repos || 0 },
  { label: t('metrics.total_orgs'), value: props.metrics.total_orgs || 0 },
  { label: t('metrics.total_pipelines'), value: props.metrics.total_pipelines || 0 },
  { label: t('metrics.avg_steps_per_workflow'), value: (props.metrics.avg_steps_per_flow || 0).toFixed(1) },
]);
</script>
