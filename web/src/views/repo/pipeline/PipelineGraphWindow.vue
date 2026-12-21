<template>
  <div class="h-screen w-screen bg-card">
    <div v-if="!pipeline" class="h-full flex items-center justify-center p-4">
      <p v-if="isNotFoundError(loadError)" class="text-lg text-muted-foreground">
        {{ t('repo.pipeline.graph.not_found') }}
      </p>
      <ErrorState v-else-if="loadError" class="w-full max-w-lg" :error="loadError" @retry="load" />
      <p v-else class="text-lg text-muted-foreground">{{ t('repo.pipeline.loading') }}</p>
    </div>
    <PipelineGraphView
      v-else
      :pipeline="pipeline"
      :selected-step-id="null"
      :repo-id="repositoryId"
      popout
      @select-step="handleStepSelection"
    />
  </div>
</template>

<script setup lang="ts">
import ErrorState from '~/components/layout/ErrorState.vue';
import PipelineGraphView from '~/components/repo/pipeline/graph/PipelineGraphView.vue';
import { isNotFoundError } from '~/lib/api/error-title';
import { openStepInOpener } from '~/lib/pipeline-graph-window';
import { usePipelineStore } from '~/store/pipelines';
import { useRepoStore } from '~/store/repos';
import { computed, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

const props = defineProps<{
  repoId: string;
  pipelineId: string;
}>();

const { t } = useI18n();
const router = useRouter();
const pipelineStore = usePipelineStore();
const repoStore = useRepoStore();

const repositoryId = computed(() => Number.parseInt(props.repoId, 10));
const pipelineNumber = computed(() => Number.parseInt(props.pipelineId, 10));
const pipeline = pipelineStore.getPipeline(
  repositoryId,
  computed(() => props.pipelineId),
);
const repo = repoStore.getRepo(repositoryId);

// Set when the pipeline could not be fetched, so the window does not wait forever.
const loadError = ref<unknown>();

async function load(): Promise<void> {
  loadError.value = undefined;
  try {
    await Promise.all([
      pipelineStore.loadPipeline(repositoryId.value, pipelineNumber.value, { silent: true }),
      repoStore.loadRepo(repositoryId.value),
    ]);
  } catch (error) {
    loadError.value = error;
  }
}

onMounted(load);
watch([repositoryId, pipelineNumber], load);
// Events broadcast while the connection was down are lost, so refetch after a reconnect.
watch(
  () => pipelineStore.sseConnectionId,
  () => {
    void load();
  },
);

watch(
  [repo, pipeline],
  () => {
    if (repo.value && pipeline.value) {
      document.title = t('repo.pipeline.graph.window_title', {
        repo: repo.value.full_name,
        number: pipeline.value.number,
      });
    }
  },
  { immediate: true },
);

async function handleStepSelection(stepId: number): Promise<void> {
  const target = { repoId: props.repoId, pipelineId: props.pipelineId, stepId };
  if (openStepInOpener(target)) {
    return;
  }
  await router.push({
    name: 'repo-pipeline',
    params: { repoId: target.repoId, pipelineId: target.pipelineId, stepId: String(stepId) },
  });
}
</script>
