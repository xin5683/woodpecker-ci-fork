<template>
  <div v-if="metrics" class="grid items-start gap-4 lg:grid-cols-2">
    <MetricChart
      v-if="topRepos.length > 0"
      :title="$t('admin.settings.metrics.charts.pipelines_by_repo')"
      :labels="repoNames"
      :values="topRepos.map((r) => r.pipeline_count)"
      unit="count"
      orientation="horizontal"
      :series-label="$t('admin.settings.metrics.charts.dataset.pipelines')"
      :category-label="$t('metrics.chart.repository')"
    />
    <MetricChart
      v-if="topOrgs.length > 0"
      :title="$t('admin.settings.metrics.charts.pipelines_by_org')"
      :labels="orgNames"
      :values="topOrgs.map((o) => o.pipeline_count)"
      unit="count"
      orientation="horizontal"
      :series-label="$t('admin.settings.metrics.charts.dataset.pipelines')"
      :category-label="$t('metrics.chart.organization')"
    />
    <MetricChart
      v-if="topRepos.length > 0"
      :title="$t('admin.settings.metrics.charts.avg_build_time_by_repo')"
      :labels="repoNames"
      :values="topRepos.map((r) => r.avg_build_time)"
      unit="seconds"
      orientation="horizontal"
      :series-label="$t('admin.settings.metrics.charts.dataset.avg_build_time')"
      :category-label="$t('metrics.chart.repository')"
    />
    <MetricChart
      v-if="topOrgs.length > 0"
      :title="$t('admin.settings.metrics.charts.avg_build_time_by_org')"
      :labels="orgNames"
      :values="topOrgs.map((o) => o.avg_build_time)"
      unit="seconds"
      orientation="horizontal"
      :series-label="$t('admin.settings.metrics.charts.dataset.avg_build_time')"
      :category-label="$t('metrics.chart.organization')"
    />
    <MetricChart
      v-if="topRepos.length > 0"
      :title="$t('admin.settings.metrics.charts.total_build_time_by_repo')"
      :labels="repoNames"
      :values="topRepos.map((r) => r.total_build_time)"
      unit="seconds"
      orientation="horizontal"
      :series-label="$t('admin.settings.metrics.charts.dataset.total_build_time')"
      :category-label="$t('metrics.chart.repository')"
    />
    <MetricChart
      v-if="topOrgs.length > 0"
      :title="$t('admin.settings.metrics.charts.total_build_time_by_org')"
      :labels="orgNames"
      :values="topOrgs.map((o) => o.total_build_time)"
      unit="seconds"
      orientation="horizontal"
      :series-label="$t('admin.settings.metrics.charts.dataset.total_build_time')"
      :category-label="$t('metrics.chart.organization')"
    />
    <MetricChart
      v-if="topAgents.length > 0"
      :title="$t('admin.settings.metrics.charts.workflows_by_agent')"
      :labels="topAgents.map((a) => a.agent_name)"
      :values="topAgents.map((a) => a.workflow_count)"
      unit="count"
      orientation="horizontal"
      :series-label="$t('admin.settings.metrics.charts.dataset.workflows')"
      :category-label="$t('metrics.chart.agent')"
    />
  </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';

import MetricChart from '~/components/metrics/MetricChart.vue';
import type { AdminMetrics } from '~/lib/api/types';

const props = defineProps<{
  metrics: AdminMetrics | undefined;
}>();

const topAgents = computed(() => {
  if (!props.metrics?.agent_details) return [];
  return props.metrics.agent_details.toSorted((a, b) => b.workflow_count - a.workflow_count).slice(0, 10);
});

const topRepos = computed(() => {
  if (!props.metrics?.repo_details) return [];
  return props.metrics.repo_details.toSorted((a, b) => b.pipeline_count - a.pipeline_count).slice(0, 10);
});

const topOrgs = computed(() => {
  if (!props.metrics?.org_details) return [];
  return props.metrics.org_details.toSorted((a, b) => b.pipeline_count - a.pipeline_count).slice(0, 10);
});

const repoNames = computed(() => topRepos.value.map((r) => r.repo_full_name));
const orgNames = computed(() => topOrgs.value.map((o) => o.org_name));
</script>
