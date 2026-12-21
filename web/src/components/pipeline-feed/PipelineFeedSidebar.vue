<template>
  <Sheet :open="isOpen" @update:open="(open) => !open && close()">
    <!-- It opens from the queue's own place: beside the sidebar's edge, or from the bottom on a phone. -->
    <!-- On a desktop it fades in with a small nudge over a light dim, so the page stays in view. -->
    <SheetContent
      :side="isPhone ? 'bottom' : 'left'"
      :subtle="!isPhone"
      :overlay-class="isPhone ? undefined : 'bg-black/20'"
      class="p-0 gap-0"
      :class="
        isPhone ? 'h-[80dvh] max-h-[calc(100dvh-env(safe-area-inset-top)-2rem)] rounded-t-xl' : 'w-full sm:max-w-sm'
      "
      :style="isPhone ? undefined : { left: sidebarEdge }"
      data-testid="queue-panel"
    >
      <SheetHeader class="px-4 py-3 border-b border-border gap-0">
        <SheetTitle>{{ $t('nav_queue') }}</SheetTitle>
        <SheetDescription class="sr-only">{{ $t('pipeline_feed') }}</SheetDescription>
      </SheetHeader>
      <div class="flex min-h-0 flex-1 flex-col overflow-y-auto">
        <template v-if="attentionPipelines.length > 0 || pendingWorkflowApprovals.length > 0">
          <h3 class="flex items-center justify-between" :class="SECTION_CLASS" data-testid="feed-section-attention">
            {{ $t('pipeline_feed_sections.attention') }}
            <button
              v-if="dismissibleAttention.length > 0"
              type="button"
              class="-my-1 rounded px-1.5 py-0.5 hover:bg-accent hover:text-foreground"
              data-testid="feed-attention-clear"
              @click="dismiss(...dismissibleAttention.map((p) => p.id))"
            >
              {{ $t('pipeline_feed_clear_failures') }}
            </button>
          </h3>
          <router-link
            v-for="pipeline in attentionPipelines"
            :key="pipeline.id"
            :to="pipelineRoute(pipeline)"
            :class="ROW_CLASS"
            @click="close"
          >
            <PipelineFeedItem
              :pipeline="pipeline"
              :dismissible="FAILED_STATUSES.has(pipeline.status)"
              @dismiss="dismiss(pipeline.id)"
            />
          </router-link>
          <router-link
            v-for="item in pendingWorkflowApprovals"
            :key="item.workflow.id"
            :to="{
              name: 'repo-pipeline',
              params: { repoId: item.repo_id, pipelineId: item.pipeline_number },
            }"
            :class="ROW_CLASS"
            data-testid="feed-approval"
            @click="close"
          >
            <div class="flex w-full min-w-0 gap-3 items-start text-foreground">
              <Icon name="ph:lock" class="size-4 shrink-0 mt-0.5 text-warning" />
              <div class="flex min-w-0 flex-1 flex-col gap-1">
                <span class="truncate text-sm font-medium text-foreground" :title="item.workflow.name">
                  {{ item.workflow.name }}
                </span>
                <span class="flex min-w-0 items-center gap-2 text-xs text-muted-foreground whitespace-nowrap">
                  <span class="min-w-0 truncate" :title="item.repo_full_name">{{ item.repo_full_name }}</span>
                  <span class="ml-auto shrink-0 tabular-nums">
                    {{ $t('navbar.approvals.pipeline_ref', { number: item.pipeline_number }) }}
                  </span>
                </span>
              </div>
            </div>
          </router-link>
        </template>
        <template v-if="activePipelines.length > 0">
          <h3 :class="SECTION_CLASS" data-testid="feed-section-active">{{ $t('pipeline_feed_sections.active') }}</h3>
          <router-link
            v-for="pipeline in activePipelines"
            :key="pipeline.id"
            :to="pipelineRoute(pipeline)"
            :class="ROW_CLASS"
            @click="close"
          >
            <PipelineFeedItem :pipeline="pipeline" />
          </router-link>
        </template>
        <template v-if="recentPipelines.length > 0">
          <h3 :class="SECTION_CLASS" data-testid="feed-section-recent">{{ $t('pipeline_feed_sections.recent') }}</h3>
          <router-link
            v-for="pipeline in recentPipelines"
            :key="pipeline.id"
            :to="pipelineRoute(pipeline)"
            :class="ROW_CLASS"
            @click="close"
          >
            <PipelineFeedItem :pipeline="pipeline" />
          </router-link>
        </template>
        <div
          v-if="sortedPipelines.length === 0 && pendingWorkflowApprovals.length === 0"
          class="flex items-center justify-center h-32"
        >
          <span class="text-sm text-muted-foreground">{{ $t('repo.pipeline.no_pipelines') }}</span>
        </div>
      </div>
    </SheetContent>
  </Sheet>
</template>

<script lang="ts" setup>
import { useMediaQuery } from '@vueuse/core';
import { computed, watch } from 'vue';
import { useRoute } from 'vue-router';

import Icon from '~/components/atomic/Icon.vue';
import PipelineFeedItem from '~/components/pipeline-feed/PipelineFeedItem.vue';
import { Sheet, SheetContent } from '~/components/ui/sheet';
import { useSidebar } from '~/components/ui/sidebar';
import { SIDEBAR_WIDTH, SIDEBAR_WIDTH_ICON } from '~/components/ui/sidebar/utils';
import SheetDescription from '~/components/ui/sheet/SheetDescription.vue';
import SheetHeader from '~/components/ui/sheet/SheetHeader.vue';
import SheetTitle from '~/components/ui/sheet/SheetTitle.vue';
import usePipelineFeed from '~/compositions/usePipelineFeed';
import usePipelineFeedDismissals from '~/compositions/usePipelineFeedDismissals';
import type { PipelineFeed } from '~/lib/api/types';

const SECTION_CLASS = 'border-b border-border bg-muted/40 px-4 py-2 text-xs font-medium text-muted-foreground';
const ROW_CLASS = 'flex w-full border-b border-border px-4 py-3 transition-colors hover:bg-accent';
const FAILED_STATUSES = new Set(['failure', 'error']);
const ACTIVE_STATUSES = new Set(['pending', 'preparing', 'running', 'started']);
// An old failure is history. Left in here, it would bury what is running now.
const ATTENTION_WINDOW_SECONDS = 24 * 60 * 60;
const BRANCH_REF_PREFIX = /^refs\/heads\//;

const route = useRoute();
const isPhone = useMediaQuery('(max-width: 47.99rem)');
// The sheet renders in a portal, outside the provider that sets the sidebar's width variables.
const { state: sidebarState } = useSidebar();
const sidebarEdge = computed(() => (sidebarState.value === 'collapsed' ? SIDEBAR_WIDTH_ICON : SIDEBAR_WIDTH));
const pipelineFeed = usePipelineFeed();
const { close, isOpen, sortedPipelines, pendingWorkflowApprovals } = pipelineFeed;
const { isDismissed, dismiss } = usePipelineFeedDismissals();

// Close sidebar when route changes (handles mobile navigation)
watch(
  () => route.fullPath,
  () => {
    if (isOpen.value) {
      close();
    }
  },
);

function pipelineRoute(pipeline: PipelineFeed) {
  return { name: 'repo-pipeline', params: { repoId: pipeline.repo_id, pipelineId: pipeline.number } };
}

// Pipelines with the same key run the same thing: a restart, a later push to
// the branch or pull request, or the next run of a cron job.
function supersedeKey(pipeline: PipelineFeed): string {
  const ref = pipeline.ref.replace(BRANCH_REF_PREFIX, '');
  const variant =
    pipeline.event === 'cron' ? pipeline.message : pipeline.event === 'deployment' ? pipeline.deploy_to : '';
  return `${pipeline.repo_id}|${ref}|${pipeline.event === 'cron' ? 'cron' : ''}|${variant}`;
}

// The newest pipeline number seen for each key.
const latestByKey = computed(() => {
  const latest = new Map<string, number>();
  for (const p of sortedPipelines.value) {
    const key = supersedeKey(p);
    latest.set(key, Math.max(latest.get(key) ?? 0, p.number));
  }
  return latest;
});

function needsAttention(pipeline: PipelineFeed): boolean {
  if (pipeline.status === 'blocked') return true;
  if (!FAILED_STATUSES.has(pipeline.status) || isDismissed(pipeline.id)) return false;
  // A newer run of the same thing has replaced this failure.
  if ((latestByKey.value.get(supersedeKey(pipeline)) ?? 0) > pipeline.number) return false;
  const age = Date.now() / 1000 - (pipeline.finished || pipeline.created);
  return age < ATTENTION_WINDOW_SECONDS;
}

const attentionPipelines = computed(() =>
  sortedPipelines.value
    .filter((p) => needsAttention(p))
    .toSorted((a, b) => Number(FAILED_STATUSES.has(b.status)) - Number(FAILED_STATUSES.has(a.status))),
);

const dismissibleAttention = computed(() => attentionPipelines.value.filter((p) => FAILED_STATUSES.has(p.status)));

const activePipelines = computed(() => sortedPipelines.value.filter((p) => ACTIVE_STATUSES.has(p.status)));

const recentPipelines = computed(() =>
  sortedPipelines.value.filter((p) => !needsAttention(p) && !ACTIVE_STATUSES.has(p.status)),
);
</script>
