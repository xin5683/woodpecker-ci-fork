<template>
  <div
    v-if="pipeline"
    ref="rowRef"
    data-list-row
    :data-list-row-key="`pipeline-${repo.id}-${pipeline.number}`"
    tabindex="-1"
    role="row"
    :aria-label="rowLabel"
    class="flex items-center gap-2 min-w-0 w-full"
  >
    <!-- Checkbox positioned outside the main item with fixed width spacer -->
    <div
      v-if="showCheckbox"
      role="gridcell"
      aria-colindex="1"
      class="w-7 shrink-0 flex items-center justify-center"
      @click.stop
    >
      <Checkbox
        :aria-label="$t('list_rows.select_pipeline', { number: pipeline.number })"
        :checked="isSelected"
        @update:checked="$emit('toggleSelect')"
      />
    </div>

    <!-- Main pipeline item -->
    <ListItem
      class="pipeline-row group relative overflow-visible! flex-1 py-2.5! pl-0! pr-2! min-w-0 border-l-0! shadow-none! rounded-none! border-r-0! border-t-0! dark:bg-transparent! hover:bg-foreground/5!"
      :class="{ 'bg-muted': isSelected, 'pipeline-row--deploy': isDeploy }"
      :data-deploy="isDeploy || undefined"
    >
      <div v-bind="cell(1)" class="pipeline-state flex shrink-0 items-start justify-center">
        <PipelineStatusIcon class="shrink-0" :status="pipeline.status" size="1rem" />
      </div>

      <div v-bind="cell(2)" class="pipeline-title min-w-0">
        <RouterLink
          :to="to || { name: 'repo-pipeline', params: { repoId: repo.id, pipelineId: pipeline.number } }"
          :aria-label="rowLabel"
          class="primary-link min-w-0 font-medium text-foreground focus-visible:outline-2 focus-visible:outline-ring"
          :title="displayTitle"
        >
          <InlineMarkdown :content="shortDisplayTitle" />
        </RouterLink>
      </div>

      <div class="pipeline-meta min-w-0 text-sm text-muted-foreground tabular-nums">
        <span
          aria-hidden="true"
          class="pipeline-word shrink-0 font-medium"
          :class="pipelineStatusClasses[pipeline.status]"
          >{{ statusLabels[pipeline.status] }}</span
        >
        <span class="pipeline-number shrink-0">{{ `#${pipeline.number}` }}</span>
        <span class="pipeline-event shrink-0" :class="{ 'pipeline-event--deploy': isDeploy }">{{
          pipelineEventTitle
        }}</span>
        <!-- Deploys are rare and change a live system, so the target stands out instead of hiding in the run page. -->
        <span
          v-if="isDeploy"
          class="pipeline-env inline-flex shrink-0 items-center gap-1"
          :title="$t('list_rows.deploys_to', { environment: deployTarget })"
          data-testid="pipeline-env"
        >
          <Icon name="ph:arrow-right" class="size-3 shrink-0" />
          <span class="max-w-40 truncate">{{ deployTarget }}</span>
        </span>
        <div v-bind="cell(3)" class="pipeline-ref flex min-w-0 items-center gap-1.5">
          <Icon :name="refIcon" size="0.875rem" class="shrink-0" />
          <span class="truncate" :title="`${prettyRef} (${rawPrettyRef})`">{{ prettyRef }}</span>
          <RouterLink
            v-if="issueCount > 0"
            :to="{ name: 'repo-pipeline-errors', params: { repoId: repo.id, pipelineId: pipeline.number } }"
            :aria-label="`#${pipeline.number}: ${issueLabel}`"
            :title="issueLabel"
            class="pipeline-issues inline-flex shrink-0 items-center gap-1 hover:text-foreground"
            :class="{ 'text-status-failure': errorCount > 0 }"
            @click.stop
          >
            <Icon name="alert" class="size-3" />
            {{ issueCount }}
          </RouterLink>
          <RouterLink
            v-if="pipeline.parent"
            :to="{ name: 'repo-pipeline', params: { repoId: repo.id, pipelineId: pipeline.parent } }"
            class="relative z-10 inline-flex shrink-0 items-center gap-1 text-xs text-muted-foreground hover:text-foreground"
            :aria-label="$t('list_rows.restart_of', { number: pipeline.parent })"
            :title="$t('list_rows.restart_of', { number: pipeline.parent })"
          >
            <Icon name="ph:arrow-counter-clockwise" class="size-3" />
            <span class="tabular-nums">{{ `#${pipeline.parent}` }}</span>
          </RouterLink>
        </div>
      </div>

      <div class="pipeline-facts min-w-0 text-sm text-muted-foreground tabular-nums">
        <span v-bind="cell(4)" class="pipeline-commit" :title="$t('list_rows.columns.commit')">
          <Icon name="commit" class="size-3.5 shrink-0" /><span class="font-mono text-xs">{{
            pipeline.commit.slice(0, 7)
          }}</span>
        </span>
        <span v-bind="cell(5)" class="pipeline-duration" :title="$t('repo.pipeline.duration')">
          <Icon name="duration" class="size-3.5 shrink-0" /><span>{{ compactDuration }}</span>
        </span>
        <time
          v-bind="cell(6)"
          class="pipeline-age"
          :title="$t('repo.pipeline.created', { created })"
          :datetime="new Date(pipeline.created * 1000).toISOString()"
          ><Icon name="ph:clock" class="size-3.5 shrink-0" /><span>{{ relativeAge }}</span></time
        >
        <div v-bind="cell(7)" class="pipeline-author min-w-0">
          <Icon v-if="pipeline.event === 'cron'" name="cron" class="size-4 shrink-0" />
          <span v-else class="pipeline-avatar"
            ><UserAvatar
              :avatar-url="pipeline.author_avatar"
              :username="pipeline.author"
              :forge-id="repo.forge_id"
              size="sm"
          /></span>
          <span class="truncate">{{ authorName }}</span>
        </div>
      </div>

      <div v-bind="cell(8)" class="pipeline-action-cell flex items-center justify-end gap-1">
        <Button
          v-if="canRerun && failed"
          variant="outline"
          size="sm"
          class="pipeline-rerun pipeline-actions"
          :aria-busy="isRerunning"
          :aria-label="$t('list_rows.rerun_pipeline', { number: pipeline.number })"
          :disabled="isRerunning"
          data-testid="pipeline-rerun"
          @click="rerunPipeline"
        >
          <Icon v-if="isRerunning" name="spinner" class="size-4 animate-spin" />
          {{ $t('repo.pipeline.actions.restart') }}
        </Button>
        <!-- A run in flight can be stopped from the row; the dialog still asks first. -->
        <Button
          v-else-if="canCancel"
          variant="destructive-outline"
          size="sm"
          class="pipeline-cancel pipeline-actions"
          :aria-busy="isCanceling"
          :aria-label="$t('list_rows.cancel_pipeline', { number: pipeline.number })"
          :disabled="isCanceling"
          data-testid="pipeline-cancel"
          @click.stop.prevent="showCancelDialog = true"
        >
          <Icon v-if="isCanceling" name="spinner" class="size-4 animate-spin" />
          {{ $t('repo.pipeline.actions.cancel') }}
        </Button>
        <Button
          v-else-if="canApprove"
          variant="outline"
          size="sm"
          class="pipeline-approve pipeline-actions"
          as-child
          data-testid="pipeline-approve"
        >
          <RouterLink
            :to="{ name: 'repo-pipeline', params: { repoId: repo.id, pipelineId: pipeline.number } }"
            :aria-label="$t('list_rows.review_approval', { number: pipeline.number })"
            >{{ $t('workflow.approval.approve') }}</RouterLink
          >
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button
              variant="ghost"
              size="icon-sm"
              class="pipeline-actions pipeline-menu row-action relative z-10"
              :aria-busy="isRerunning || isCanceling"
              :aria-label="$t('list_rows.pipeline_actions', { number: pipeline.number })"
            >
              <Icon
                :name="isRerunning || isCanceling ? 'spinner' : 'dots'"
                :class="{ 'animate-spin': isRerunning || isCanceling }"
                class="size-4"
              />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" class="min-w-56">
            <DropdownMenuItem
              v-if="repoPermissions.push && isActive"
              :aria-label="$t('list_rows.cancel_pipeline', { number: pipeline.number })"
              :disabled="isCanceling"
              @select="showCancelDialog = true"
            >
              <Icon :name="isCanceling ? 'spinner' : 'ph:square'" :class="{ 'animate-spin': isCanceling }" />
              {{ $t('list_rows.cancel_pipeline', { number: pipeline.number }) }}
            </DropdownMenuItem>
            <DropdownMenuItem
              v-else-if="canRerun"
              :aria-label="$t('list_rows.rerun_pipeline', { number: pipeline.number })"
              :disabled="isRerunning"
              data-testid="pipeline-rerun-menu"
              @select="rerunPipeline"
            >
              <Icon
                :name="isRerunning ? 'spinner' : 'ph:arrow-counter-clockwise'"
                :class="{ 'animate-spin': isRerunning }"
              />
              {{ $t('list_rows.rerun_pipeline', { number: pipeline.number }) }}
            </DropdownMenuItem>
            <DropdownMenuItem @select="copyPipelineNumber">
              <Icon name="ph:copy" />
              {{ $t('list_rows.copy_pipeline', { number: pipeline.number }) }}
            </DropdownMenuItem>
            <DropdownMenuItem v-if="!showCheckbox" @select="isHidden ? unhidePipeline($event) : hidePipeline($event)">
              <Icon :name="isHidden ? 'ph:eye' : 'ph:eye-slash'" />
              {{ isHidden ? $t('repo.pipeline.unhide') : $t('repo.pipeline.hide') }}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </ListItem>
    <PipelineCancelDialog
      v-model:open="showCancelDialog"
      :pipeline-number="pipeline.number"
      :pending="isCanceling"
      @confirm="cancelPipeline"
    />
  </div>
</template>

<script lang="ts" setup>
import { useListRowNavigation } from './useListRowNavigation';
import { computed, ref, toRef } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import InlineMarkdown from '~/components/atomic/InlineMarkdown.vue';
import PipelineCancelDialog from '~/components/repo/pipeline/PipelineCancelDialog.vue';
import {
  normalizePipelineRef,
  usePipelineEventLabel,
  pipelineStatusClasses,
  useListPipeline,
  usePipelineStatusLabels,
} from './pipeline-status';
import Checkbox from '~/components/ui/checkbox/Checkbox.vue';
import UserAvatar from '~/components/user/UserAvatar.vue';
import ListItem from '~/components/atomic/ListItem.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import { Button } from '~/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import type { IconNames } from '~/components/atomic/Icon.types';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import useApiClient from '~/compositions/useApiClient';
import { requiredInject } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import usePipeline from '~/compositions/usePipeline';
import { announce } from '~/lib/announce';
import type { Pipeline } from '~/lib/api/types';

const props = defineProps<{
  pipeline: Pipeline;
  isSelected?: boolean;
  showCheckbox?: boolean;
  isHidden?: boolean;
  to?: any; // Route location for navigation
}>();

const emit = defineEmits<{
  toggleSelect: [];
  hide: [pipelineId: number];
  unhide: [pipelineId: number];
}>();

// The ref's own kind; the event is spelled out beside it, so push, cron and manual all show a branch.
const REF_ICONS: Partial<Record<string, IconNames>> = {
  pull_request: 'pull-request',
  pull_request_closed: 'pull-request-closed',
  pull_request_merged: 'pull-request-merged',
  pull_request_edited: 'pull-request-edited',
  deployment: 'deployment',
  tag: 'tag',
  release: 'tag',
};

const rowRef = ref<HTMLElement | null>(null);
useListRowNavigation(rowRef);
const { t } = useI18n();
const statusLabels = usePipelineStatusLabels();
const router = useRouter();
const apiClient = useApiClient();
const notifications = useNotifications();
const repo = requiredInject('repo');
const repoPermissions = requiredInject('repo-permissions');
const showCancelDialog = ref(false);
const isRerunning = ref(false);
const isCanceling = ref(false);

const pipeline = toRef(props, 'pipeline');
const { copyText } = useActionFeedback();

async function copyPipelineNumber() {
  // The menu closes on select, so there is no control left to confirm this.
  if (await copyText(`#${pipeline.value.number}`)) {
    notifications.notify({ title: t('copied'), type: 'success' });
  }
}

const isActive = computed(() => ['pending', 'preparing', 'running', 'started'].includes(pipeline.value.status));
const failed = computed(() => ['failure', 'error'].includes(pipeline.value.status));
const canRerun = computed(() => repoPermissions.value.push && !isActive.value && pipeline.value.status !== 'blocked');
const canCancel = computed(() => repoPermissions.value.push && isActive.value);
// The decision needs the changed files and the decline option, so the row only leads to the run's approval panel.
const canApprove = computed(() => repoPermissions.value.push && pipeline.value.status === 'blocked');
const isDeploy = computed(() => pipeline.value.event === 'deployment');
// Matches the run page, which names a deploy without a target after the default environment.
const deployTarget = computed(() => pipeline.value.deploy_to || 'default');
const refIcon = computed<IconNames>(() => REF_ICONS[pipeline.value.event] ?? 'branch');
const authorName = computed(() =>
  pipeline.value.event === 'cron' ? t('repo.pipeline.event.cron') : pipeline.value.author,
);
const { message, prettyRef: rawPrettyRef, created } = usePipeline(pipeline);

const prettyRef = computed(() =>
  normalizePipelineRef(
    pipeline.value.event?.startsWith('pull_request') ? pipeline.value.branch || rawPrettyRef.value : rawPrettyRef.value,
  ),
);

const { relativeAge, compactDuration } = useListPipeline(pipeline);

// Use pipeline title if available, otherwise use message
const displayTitle = computed(() => {
  // Check if we have a title field
  if (pipeline.value.title && pipeline.value.title.trim() !== '') {
    return pipeline.value.title;
  }
  return message.value;
});

const shortDisplayTitle = computed(() => {
  return displayTitle.value.split('\n')[0];
});

const rowLabel = computed(() => {
  const label = `#${pipeline.value.number} ${shortDisplayTitle.value}, ${statusLabels.value[pipeline.value.status]}`;
  return isDeploy.value ? `${label}, ${t('list_rows.deploys_to', { environment: deployTarget.value })}` : label;
});

// Multi-select adds a first column; an explicit index keeps headers right when narrow widths hide cells.
function cell(column: number) {
  return { role: 'gridcell', 'aria-colindex': column + (props.showCheckbox ? 1 : 0) };
}

const warningCount = computed(() => {
  return pipeline.value.errors?.filter((e) => e.is_warning).length ?? 0;
});

const errorCount = computed(() => {
  return pipeline.value.errors?.filter((e) => !e.is_warning).length ?? 0;
});

const issueCount = computed(() => (errorCount.value > 0 ? errorCount.value : warningCount.value));
const issueLabel = computed(() =>
  errorCount.value > 0
    ? t('repo.pipeline.error_count', { count: errorCount.value })
    : t('repo.pipeline.warning_count', { count: warningCount.value }),
);

const eventLabel = usePipelineEventLabel();
const pipelineEventTitle = computed(() => eventLabel(pipeline.value.event));

async function rerunPipeline(event: Event) {
  event.preventDefault();
  event.stopPropagation();

  if (isRerunning.value) return;
  isRerunning.value = true;
  try {
    const newPipeline = await apiClient.restartPipeline(repo.value.id, pipeline.value.number.toString());
    // The row stays put, so the toast is the way to the new run, which a filter may hide.
    notifications.notify({
      title: t('list_rows.rerun_started', { number: newPipeline.number }),
      type: 'success',
      action: {
        label: t('list_rows.open_run'),
        onClick: () => {
          router.push({
            name: 'repo-pipeline',
            params: { repoId: repo.value.id, pipelineId: newPipeline.number },
          });
        },
      },
    });
  } catch {
    notifications.notify({
      title: t('repo.pipeline.rerun_failed'),
      type: 'error',
    });
  } finally {
    isRerunning.value = false;
  }
}

async function cancelPipeline() {
  isCanceling.value = true;
  try {
    await apiClient.cancelPipeline(repo.value.id, pipeline.value.number);
    showCancelDialog.value = false;
    announce(t('repo.pipeline.actions.notify_text_cancel_success'));
  } catch {
    notifications.notify({
      title: t('notify_title_error'),
      type: 'error',
    });
  } finally {
    isCanceling.value = false;
  }
}

function hidePipeline(event: Event) {
  event.preventDefault();
  event.stopPropagation();
  emit('hide', pipeline.value.id);
}

function unhidePipeline(event: Event) {
  event.preventDefault();
  event.stopPropagation();
  emit('unhide', pipeline.value.id);
}
</script>

<style scoped>
/* Two lines per run: the title, then state, number, event and ref. Facts (commit, duration, age, author)
   take fixed columns on wide screens so they line up across rows, and a third line below that. */
.pipeline-row {
  display: grid;
  grid-template-columns: 2rem minmax(0, 1fr) auto;
  grid-template-areas:
    'state title action'
    'state meta action'
    'state facts action';
  column-gap: 0.75rem;
  row-gap: 0.125rem;
  align-items: center;
}
.pipeline-state {
  grid-area: state;
  align-self: start;
  padding-top: 0.3rem;
}
.pipeline-title {
  grid-area: title;
}
.pipeline-meta {
  grid-area: meta;
  display: flex;
  align-items: center;
  gap: 0.75rem;
}
.pipeline-facts {
  grid-area: facts;
  display: flex;
  align-items: center;
  gap: 0.75rem;
}
.pipeline-action-cell {
  grid-area: action;
}
.primary-link {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pipeline-avatar {
  display: inline-flex;
}
.pipeline-commit,
.pipeline-duration,
.pipeline-age,
.pipeline-author {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  white-space: nowrap;
}
.pipeline-ref {
  flex: 0 1 auto;
}
/* A deploy row carries a primary-coloured bar on its leading edge and a faint tint, so it reads apart from
   the status colours and survives a quick scroll; the event word and target chip repeat the same colour. */
.pipeline-row--deploy {
  background-color: color-mix(in oklab, var(--primary) 7%, transparent);
}
.pipeline-row--deploy::before {
  content: '';
  position: absolute;
  inset-block: 0;
  left: 0;
  width: 3px;
  background-color: var(--primary);
}
.pipeline-event--deploy {
  color: var(--primary);
  font-weight: 500;
}
.pipeline-env {
  padding: 0 0.375rem;
  border: 1px solid color-mix(in oklab, var(--primary) 45%, transparent);
  border-radius: 9999px;
  color: var(--primary);
  font-weight: 500;
  line-height: 1.25rem;
}
.pipeline-issues::after {
  content: '';
  position: absolute;
  inset: -6px -4px;
}
@media (min-width: 1100px) {
  .pipeline-row {
    grid-template-columns: 2rem minmax(0, 1fr) auto 6.5rem;
    grid-template-areas:
      'state title facts action'
      'state meta facts action';
  }
  .pipeline-facts {
    display: grid;
    grid-template-columns: 6rem 5.5rem 6.5rem 10rem;
    column-gap: 1rem;
  }
}
@media (max-width: 759px) {
  .pipeline-row {
    grid-template-columns: 1.5rem minmax(0, 1fr) auto;
    grid-template-areas:
      'state title action'
      'state meta meta'
      'state facts facts';
    column-gap: 0.5rem;
    padding-left: 0.25rem;
  }
  .pipeline-action-cell {
    align-self: start;
  }
  .pipeline-title .primary-link {
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .pipeline-meta,
  .pipeline-facts {
    gap: 0.5rem;
  }
  .pipeline-avatar,
  .pipeline-menu {
    display: none;
  }
  /* A compact action beside the title, so the title keeps most of the line. */
  .pipeline-actions {
    height: 1.5rem;
    padding-inline: 0.5rem;
    font-size: 0.8125rem;
  }
}
.primary-link::after {
  content: '';
  position: absolute;
  inset: 0;
}
.pipeline-row :deep(button),
.pipeline-row :deep(a:not(.primary-link)) {
  position: relative;
  z-index: 10;
}
@media (min-width: 760px) and (hover: hover) and (pointer: fine) {
  .row-action {
    opacity: 0;
  }
  .pipeline-row:hover .row-action,
  .pipeline-row:focus-within .row-action,
  [data-list-row]:focus .row-action,
  .pipeline-row:has([data-state='open'], [aria-busy='true']) .row-action {
    opacity: 1;
  }
}
</style>

<style scoped>
[data-list-row]:focus-visible {
  outline: none;
}
[data-list-row]:focus-visible .pipeline-row {
  outline: 2px solid var(--ring);
  outline-offset: -2px;
}
@media (pointer: coarse) {
  /* Compact actions keep a finger-sized target through an invisible margin rather than a taller button. */
  .pipeline-actions {
    min-height: 0;
    min-width: 0;
  }
  .pipeline-actions::after {
    content: '';
    position: absolute;
    inset: -0.5rem -0.25rem;
  }
}
</style>
