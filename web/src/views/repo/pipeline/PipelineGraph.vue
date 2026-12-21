<template>
  <div class="flex flex-col h-full p-2 md:p-6">
    <PageState
      v-if="!pipeline.workflows || pipeline.workflows.length === 0"
      empty
      :loading="!load.loaded.value && load.loading.value"
      :error="load.loaded.value ? undefined : load.error.value"
      @retry="load.reload"
    >
      <template #empty>
        <EmptyState icon="tasks" :title="t('repo.pipeline.no_pipeline_steps')" />
      </template>
    </PageState>
    <div v-else class="flex-1 min-h-0 border border-border rounded-lg overflow-hidden bg-card">
      <PipelineGraphView
        :pipeline="pipeline"
        :selected-step-id="selectedStepId"
        :repo-id="repoId"
        @select-step="handleStepSelection"
        @pop-out="handlePopOut"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import EmptyState from '~/components/layout/EmptyState.vue';
import PageState from '~/components/layout/PageState.vue';
import PipelineGraphView from '~/components/repo/pipeline/graph/PipelineGraphView.vue';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { requiredInject } from '~/compositions/useInjectProvide';
import { openGraphWindow } from '~/lib/pipeline-graph-window';

const route = useRoute();
const router = useRouter();
const { t } = useI18n();

const pipeline = requiredInject('pipeline');
const repo = requiredInject('repo');
const load = requiredInject('pipeline-load');
const repoId = computed(() => Number.parseInt(String(route.params.repoId), 10));

// "Show in graph" and the DAG tab pass the selected step as `?step=<pid>`.
const selectedStepId = computed(() => {
  const step = route.query.step;
  const pid = typeof step === 'string' ? Number.parseInt(step, 10) : Number.NaN;
  return Number.isNaN(pid) ? null : pid;
});

const handleStepSelection = (stepId: number) => {
  router.replace({
    name: 'repo-pipeline',
    params: { ...route.params, stepId: stepId.toString() },
  });
};

const handlePopOut = () => {
  const repoId = String(route.params.repoId);
  const pipelineId = String(route.params.pipelineId);
  const { href } = router.resolve({ name: 'repo-pipeline-graph-window', params: { repoId, pipelineId } });
  openGraphWindow(href, repoId, pipelineId);
};

useCrowTitle(
  computed(() => [
    t('repo.pipeline.graph.title'),
    t('repo.pipeline.pipeline', { pipelineId: pipeline.value.number }),
    repo.value.full_name,
  ]),
);
</script>
