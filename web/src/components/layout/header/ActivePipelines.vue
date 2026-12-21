<template>
  <PipelineLiveIndicator />
  <TooltipProvider>
    <Tooltip>
      <TooltipTrigger as-child>
        <button
          class="flex items-center justify-center gap-2 px-2 py-1.5 mr-2 rounded-md transition-colors"
          :class="[totalCount === 0 ? 'text-muted-foreground hover:bg-accent' : 'bg-accent/50 hover:bg-accent']"
          :aria-label="ariaLabel"
          data-testid="pipeline-feed-trigger"
          @click="toggle"
        >
          <!-- A phone has no room for both, and the counts are the part that went stale. -->
          <!-- One labelled count, the most urgent; the panel lists the rest. -->
          <div class="flex items-center gap-1.5" :class="{ 'max-sm:hidden': pipelineStore.sseLost }">
            <Spinner v-if="headline?.key === 'running'" class="size-4 text-info" />
            <Icon v-else-if="headline" :name="headline.icon" class="size-4 text-warning" />
            <Icon v-else name="pipelines" class="size-4" />
            <span v-if="headline" class="text-xs font-semibold leading-none tabular-nums" :class="headline.color">{{
              headline.label
            }}</span>
          </div>
          <Icon v-if="pipelineStore.sseLost" name="pipelines" class="size-4 sm:hidden" />
        </button>
      </TooltipTrigger>
      <TooltipContent side="bottom" data-testid="pipeline-feed-tooltip">
        <p class="font-medium">{{ $t('pipeline_feed') }}</p>
        <p v-for="part in countParts" :key="part">{{ part }}</p>
      </TooltipContent>
    </Tooltip>
  </TooltipProvider>
</template>

<script lang="ts" setup>
import { computed, onMounted, toRef } from 'vue';
import { useI18n } from 'vue-i18n';

import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';
import PipelineLiveIndicator from '~/components/repo/pipeline/PipelineLiveIndicator.vue';
import { Spinner } from '~/components/ui/spinner';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';
import usePipelineFeed from '~/compositions/usePipelineFeed';
import { usePipelineStore } from '~/store/pipelines';

const { t } = useI18n();
const pipelineStore = usePipelineStore();
const pipelineFeed = usePipelineFeed();
const activePipelines = toRef(pipelineFeed, 'activePipelines');
const pendingWorkflowApprovals = toRef(pipelineFeed, 'pendingWorkflowApprovals');
const { toggle } = pipelineFeed;

const runningCount = computed(
  () => activePipelines.value.filter((p) => p.status === 'running' || p.status === 'started').length,
);

const pendingCount = computed(() => activePipelines.value.filter((p) => p.status === 'pending').length);

const blockedCount = computed(() => activePipelines.value.filter((p) => p.status === 'blocked').length);

// Workflow-level approval gates the current user can act on. The endpoint
// already filters by approver permission, so the array length is the badge
// count. State is owned by usePipelineFeed so the sidebar can render the list.
const workflowApprovalCount = computed(() => pendingWorkflowApprovals.value.length);

const totalCount = computed(
  () => runningCount.value + pendingCount.value + blockedCount.value + workflowApprovalCount.value,
);

const headline = computed<{ key: string; label: string; icon: IconNames; color: string } | null>(() => {
  if (runningCount.value > 0)
    return {
      key: 'running',
      label: t('nav_queue_running', { count: runningCount.value }),
      icon: 'pipelines',
      color: 'text-info',
    };
  const approvals = blockedCount.value + workflowApprovalCount.value;
  if (approvals > 0)
    return {
      key: 'approval',
      label: t('nav_queue_approval', { count: approvals }),
      icon: 'ph:lock',
      color: 'text-warning',
    };
  if (pendingCount.value > 0)
    return {
      key: 'pending',
      label: t('nav_queue_pending', { count: pendingCount.value }),
      icon: 'status-pending',
      color: 'text-warning',
    };
  return null;
});

const countParts = computed(() => {
  const parts: string[] = [];
  if (runningCount.value > 0) {
    parts.push(`${t('repo.pipeline.status.running')}: ${runningCount.value}`);
  }
  if (pendingCount.value > 0) {
    parts.push(`${t('repo.pipeline.status.pending')}: ${pendingCount.value}`);
  }
  if (blockedCount.value > 0) {
    parts.push(`${t('navbar.approvals.pipelines')}: ${blockedCount.value}`);
  }
  if (workflowApprovalCount.value > 0) {
    parts.push(`${t('navbar.approvals.workflows')}: ${workflowApprovalCount.value}`);
  }
  return parts;
});

const ariaLabel = computed(() =>
  countParts.value.length > 0 ? `${t('pipeline_feed')}: ${countParts.value.join(', ')}` : t('pipeline_feed'),
);

onMounted(async () => {
  await pipelineFeed.load();
});
</script>
