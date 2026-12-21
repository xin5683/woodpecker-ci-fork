<template>
  <div v-if="pipeline" class="flex w-full min-w-0 gap-3 items-start text-foreground">
    <span
      class="mt-0.5 shrink-0 pointer-coarse:mt-2"
      :title="statusLabels[pipeline.status]"
      data-testid="feed-item-status"
    >
      <PipelineStatusIcon :status="pipeline.status" class="size-4" />
      <span class="sr-only">{{ statusLabels[pipeline.status] }}</span>
    </span>
    <div class="flex min-w-0 flex-1 flex-col gap-1">
      <div class="flex min-w-0 items-center gap-2">
        <span
          class="min-w-0 flex-1 truncate text-sm"
          :class="needsAttention(pipeline.status) ? 'font-medium' : 'text-foreground/80'"
          :title="message"
          ><InlineMarkdown :content="shortMessage"
        /></span>
        <IconButton
          v-if="canPush && isActive"
          class="-my-1.5 shrink-0 text-destructive hover:bg-destructive/10!"
          data-testid="feed-item-cancel"
          :title="$t('list_rows.cancel_pipeline', { number: pipeline.number })"
          :is-loading="isCanceling"
          @click.stop.prevent="showCancelDialog = true"
        >
          <Icon v-if="!isCanceling" name="ph:square" class="size-4" />
        </IconButton>
        <IconButton
          v-else-if="canPush"
          class="-my-1.5 shrink-0 text-muted-foreground"
          data-testid="feed-item-restart"
          :title="$t('repo.pipeline.actions.restart')"
          :is-loading="isRestarting"
          @click.stop.prevent="restartPipeline"
        >
          <Icon v-if="!isRestarting" name="ph:arrow-clockwise" class="size-4" />
        </IconButton>
        <IconButton
          v-if="dismissible"
          class="-my-1.5 shrink-0 text-muted-foreground"
          data-testid="feed-item-dismiss"
          :title="$t('pipeline_feed_dismiss')"
          @click.stop.prevent="emit('dismiss')"
        >
          <Icon name="ph:x" class="size-4" />
        </IconButton>
      </div>
      <div
        class="flex min-w-0 items-center gap-2 whitespace-nowrap text-xs text-muted-foreground tabular-nums"
        data-testid="feed-item-meta"
      >
        <router-link
          :to="{
            name: 'repo',
            params: { repoId: pipeline.repo_id },
          }"
          class="max-w-[45%] min-w-0 truncate hover:text-foreground hover:underline"
          :title="`${repo?.owner}/${repo?.name}`"
          @click.stop
          >{{ repo?.name }}</router-link
        >
        <span class="flex min-w-0 items-center gap-1" :title="prettyRef">
          <Icon :name="eventIcon" class="size-3.5 shrink-0" :class="{ 'text-primary': isDeploy }" />
          <span class="truncate">{{ prettyRef }}</span>
        </span>
        <!-- Same target chip as the repo's pipeline list, so a deploy stands out among the feed's pushes. -->
        <span
          v-if="isDeploy"
          class="feed-env flex min-w-0 shrink items-center gap-0.5"
          :title="$t('list_rows.deploys_to', { environment: deployTarget })"
          data-testid="feed-item-env"
        >
          <Icon name="ph:arrow-right" class="size-3 shrink-0" />
          <span class="truncate">{{ deployTarget }}</span>
        </span>
        <span class="ml-auto shrink-0" :title="$t('repo.pipeline.created', { created })">{{ relativeAge }}</span>
        <span class="flex shrink-0 items-center gap-0.5" :title="$t('repo.pipeline.duration')">
          <Icon name="duration" class="size-3 shrink-0" />{{ compactDuration }}
        </span>
        <TooltipProvider v-if="agentNames.length > 0">
          <Tooltip>
            <TooltipTrigger as-child>
              <span class="flex shrink-0 cursor-default items-center gap-0.5">
                <Icon name="agent" class="size-3.5 shrink-0" />
                <span v-if="agentNames.length > 1">{{ agentNames.length }}</span>
              </span>
            </TooltipTrigger>
            <TooltipContent>
              <p class="font-medium mb-1">{{ $t('pipeline_feed_agents_title') }}</p>
              <ul>
                <li v-for="name in agentNames" :key="name">{{ name }}</li>
              </ul>
            </TooltipContent>
          </Tooltip>
        </TooltipProvider>
      </div>
    </div>
    <PipelineCancelDialog
      v-model:open="showCancelDialog"
      :pipeline-number="pipeline.number"
      :pending="isCanceling"
      @confirm="cancelPipeline"
    />
  </div>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, toRef, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import type { IconNames } from '~/components/atomic/Icon.types';
import IconButton from '~/components/atomic/IconButton.vue';
import InlineMarkdown from '~/components/atomic/InlineMarkdown.vue';
import PipelineCancelDialog from '~/components/repo/pipeline/PipelineCancelDialog.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import {
  normalizePipelineRef,
  needsAttention,
  useListPipeline,
  usePipelineStatusLabels,
} from '~/components/repo/pipeline/pipeline-status';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import usePipeline from '~/compositions/usePipeline';
import { announce } from '~/lib/announce';
import type { PipelineFeed } from '~/lib/api/types';
import { usePipelineStore } from '~/store/pipelines';
import { useRepoStore } from '~/store/repos';

const props = defineProps<{
  pipeline: PipelineFeed;
  dismissible?: boolean;
}>();

const emit = defineEmits<{
  dismiss: [];
}>();

const repoStore = useRepoStore();
const pipelineStore = usePipelineStore();
const apiClient = useApiClient();
const { t } = useI18n();

const pipeline = toRef(props, 'pipeline');
const repo = repoStore.getRepo(computed(() => pipeline.value.repo_id));

const { shortMessage, message, prettyRef: rawPrettyRef, created } = usePipeline(pipeline);

const prettyRef = computed(() => normalizePipelineRef(rawPrettyRef.value));
const { relativeAge, compactDuration } = useListPipeline(pipeline);
const statusLabels = usePipelineStatusLabels();

const EVENT_ICONS: Partial<Record<PipelineFeed['event'], IconNames>> = {
  pull_request: 'pull-request',
  pull_request_closed: 'pull-request-closed',
  pull_request_merged: 'pull-request-merged',
  pull_request_edited: 'pull-request-edited',
  deployment: 'deployment',
  tag: 'tag',
  release: 'tag',
  cron: 'cron',
  manual: 'manual-pipeline',
};
const isDeploy = computed(() => pipeline.value.event === 'deployment');
const deployTarget = computed(() => pipeline.value.deploy_to || 'default');
const eventIcon = computed(() => EVENT_ICONS[pipeline.value.event] ?? 'branch');

const isActive = computed(() => ['pending', 'preparing', 'running', 'started'].includes(pipeline.value.status));

// Live events and repo lists also feed read-only repos into this sidebar
const canPush = ref(false);
onMounted(async () => {
  const permissions = await repoStore.loadRepoPermissions(pipeline.value.repo_id);
  canPush.value = permissions?.push ?? false;
});

const agentNames = computed(() => {
  const names = (pipeline.value.workflows ?? [])
    .filter((wf) => wf.agent_id && ['running', 'started'].includes(wf.state))
    .map((wf) => wf.agent_name?.trim() || `#${wf.agent_id}`);
  return [...new Set(names)];
});

const showCancelDialog = ref(false);

// The run can finish on its own while the question is open, which leaves nothing to cancel.
watch(isActive, (active) => {
  if (!active) {
    showCancelDialog.value = false;
  }
});

const { doSubmit: cancelPipelineAction, isLoading: isCanceling } = useAsyncAction(async () => {
  await apiClient.cancelPipeline(pipeline.value.repo_id, pipeline.value.number);
  showCancelDialog.value = false;
  announce(t('repo.pipeline.actions.notify_text_cancel_success'));
  await pipelineStore.loadPipelineFeed();
});

const { doSubmit: restartPipelineAction, isLoading: isRestarting } = useAsyncAction(async () => {
  await apiClient.restartPipeline(pipeline.value.repo_id, pipeline.value.number.toString(), { fork: true });
  announce(t('repo.pipeline.actions.notify_text_restart_success'));
  await pipelineStore.loadPipelineFeed();
});

async function cancelPipeline() {
  await cancelPipelineAction();
}

async function restartPipeline() {
  await restartPipelineAction();
}
</script>

<style scoped>
.feed-env {
  max-width: 35%;
  padding: 0 0.3rem;
  border: 1px solid color-mix(in oklab, var(--primary) 45%, transparent);
  border-radius: 9999px;
  color: var(--primary);
  font-weight: 500;
}
</style>
