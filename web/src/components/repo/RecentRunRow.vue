<template>
  <RouterLink
    :to="{ name: 'repo-pipeline', params: { repoId, pipelineId: run.number } }"
    class="-mx-1 flex items-center gap-2 rounded-sm px-1 py-1 text-xs hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring"
    :aria-label="`#${run.number} ${statusLabels[run.status]}`"
  >
    <PipelineStatusIcon :status="run.status" size="0.875rem" />
    <span class="shrink-0 font-medium tabular-nums">{{ `#${run.number}` }}</span>
    <span class="min-w-0 flex-1 truncate text-muted-foreground">{{ run.title || run.message }}</span>
    <time class="shrink-0 whitespace-nowrap text-muted-foreground tabular-nums">{{ relativeAge }}</time>
  </RouterLink>
</template>

<script lang="ts" setup>
import { toRef } from 'vue';

import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import { useListPipeline, usePipelineStatusLabels } from '~/components/repo/pipeline/pipeline-status';
import type { Pipeline } from '~/lib/api/types';

const props = defineProps<{
  repoId: number;
  run: Pipeline;
}>();

const statusLabels = usePipelineStatusLabels();
const { relativeAge } = useListPipeline(toRef(props, 'run'));
</script>
