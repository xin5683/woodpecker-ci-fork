<template>
  <div
    v-if="repo && repo.active"
    ref="cardRef"
    data-list-row
    :data-list-row-key="`repo-${repo.id}`"
    :aria-label="rowLabel"
    tabindex="-1"
    role="row"
    class="flex items-center gap-2 min-w-0 w-full"
  >
    <div
      v-if="showDragHandle"
      class="drag-handle hidden sm:flex w-8 shrink-0 cursor-grab justify-center text-muted-foreground"
    >
      <Icon name="ph:dots-six-vertical" class="size-5" />
    </div>
    <ListItem
      class="repo-row group relative overflow-visible! flex-1 min-w-0 pl-0! pr-2! py-2.5! border-l-0! shadow-none! rounded-none! border-r-0! border-t-0! dark:bg-transparent! hover:bg-foreground/5!"
    >
      <div role="gridcell" aria-colindex="1" class="repo-status-cell flex justify-center">
        <HoverCard v-if="lastPipeline" :open-delay="150" :close-delay="100">
          <HoverCardTrigger as-child>
            <RouterLink
              :to="latestPipelineRoute"
              class="repo-status relative z-10 shrink-0 self-center"
              :aria-label="`#${lastPipeline.number} ${statusLabels[lastPipeline.status]}`"
            >
              <PipelineStatusIcon :status="lastPipeline.status" size="1rem" />
            </RouterLink>
          </HoverCardTrigger>
          <HoverCardContent v-if="recentPipelines.length" side="right" align="start" class="w-80 p-2">
            <p class="px-1 pb-1 text-xs font-medium text-muted-foreground">{{ $t('list_rows.recent_pipelines') }}</p>
            <RecentRunRow v-for="pipeline in recentPipelines" :key="pipeline.id" :repo-id="repo.id" :run="pipeline" />
          </HoverCardContent>
        </HoverCard>
        <Icon v-else name="repo" size="1rem" class="shrink-0 text-muted-foreground" />
      </div>
      <div role="gridcell" aria-colindex="2" class="repo-title flex min-w-0 items-center gap-2">
        <RouterLink
          :to="repoRoute"
          class="repo-name block font-medium leading-5 focus-visible:outline-2 focus-visible:outline-ring"
          :class="failed ? 'relative z-10 w-fit max-w-full hover:underline' : 'primary-link'"
          :aria-label="`${repo.owner} / ${repo.name}, ${lastPipeline ? statusLabels[lastPipeline.status] : $t('repo.pipeline.no_pipelines')}`"
        >
          <span v-if="!hideOwner" class="repo-owner font-normal text-muted-foreground"
            >{{ repo.owner }}<!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
            <span aria-hidden="true">/</span></span
          >
          <span class="repo-identity">{{ repo.name }}</span>
        </RouterLink>
        <Badge v-if="repo.hidden" variant="secondary" class="shrink-0 rounded-sm px-1 font-normal">{{
          $t('repositories.hidden_badge')
        }}</Badge>
      </div>
      <div class="repo-run min-w-0 text-sm text-muted-foreground tabular-nums">
        <template v-if="lastPipeline">
          <span
            aria-hidden="true"
            class="repo-state shrink-0 font-medium"
            :class="pipelineStatusClasses[lastPipeline.status]"
            >{{ statusLabels[lastPipeline.status] }}</span
          >
          <span class="repo-number shrink-0">{{ `#${lastPipeline.number}` }}</span>
          <RouterLink
            :to="latestPipelineRoute"
            class="repo-commit min-w-0 truncate hover:text-foreground hover:underline"
            :class="failed ? 'primary-link' : 'relative z-10'"
            :aria-label="failed ? rowLabel : undefined"
            :title="lastPipeline.title || shortMessage"
          >
            {{ failureSummary || lastPipeline.title || shortMessage }}
          </RouterLink>
        </template>
        <p v-else class="repo-empty">{{ $t('list_rows.no_pipelines_yet') }}</p>
      </div>
      <div v-if="lastPipeline" class="repo-facts min-w-0 text-sm text-muted-foreground tabular-nums">
        <span role="gridcell" aria-colindex="3" class="repo-ref min-w-0" :title="pipelineRef">
          <Icon :name="refIcon" class="size-3.5 shrink-0" /><span class="truncate">{{ pipelineRef }}</span>
        </span>
        <span role="gridcell" aria-colindex="4" class="repo-duration" :title="$t('repo.pipeline.duration')">
          <Icon name="duration" class="size-3.5 shrink-0" /><span>{{ compactDuration }}</span>
        </span>
        <time
          role="gridcell"
          aria-colindex="5"
          class="repo-age"
          :title="$t('repo.pipeline.created', { created })"
          :datetime="new Date(lastPipeline.created * 1000).toISOString()"
          ><Icon name="ph:clock" class="size-3.5 shrink-0" /><span>{{ relativeAge }}</span></time
        >
      </div>
      <div role="gridcell" aria-colindex="6" class="row-actions relative z-10 flex items-center justify-end gap-1">
        <!-- The latest run can be stopped from the overview; the dialog still asks first. -->
        <Button
          v-if="canCancel"
          variant="destructive-outline"
          size="sm"
          class="repo-cancel relative"
          :aria-busy="isCanceling"
          :aria-label="$t('list_rows.cancel_pipeline', { number: lastPipeline!.number })"
          :disabled="isCanceling"
          data-testid="repo-cancel"
          @click.stop.prevent="showCancelDialog = true"
        >
          <Icon v-if="isCanceling" name="spinner" class="size-4 animate-spin" />
          {{ $t('repo.pipeline.actions.cancel') }}
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button
              variant="ghost"
              size="icon-sm"
              class="row-menu"
              :aria-busy="isRerunning"
              :aria-label="$t('list_rows.repo_actions', { repo: repo.full_name })"
            >
              <Icon :name="isRerunning ? 'spinner' : 'dots'" :class="{ 'animate-spin': isRerunning }" class="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" class="w-64">
            <DropdownMenuLabel v-if="visibilityLabel" class="flex items-center gap-1 font-normal text-muted-foreground">
              <Icon name="ph:lock" class="size-3" />{{ visibilityLabel }}
            </DropdownMenuLabel>
            <DropdownMenuLabel v-if="lastPipeline" class="font-normal text-muted-foreground sm:hidden">
              <span class="inline-flex items-center gap-1" :title="$t('repo.pipeline.duration')"
                ><Icon name="duration" class="size-3 shrink-0" />{{ compactDuration }}</span
              >
            </DropdownMenuLabel>
            <DropdownMenuItem v-if="failed" as-child class="sm:hidden">
              <RouterLink :to="repoRoute"
                ><Icon name="repo" class="size-4" />{{ $t('list_rows.open_repository') }}</RouterLink
              >
            </DropdownMenuItem>
            <DropdownMenuItem v-else-if="lastPipeline && !recentPipelines.length" as-child class="sm:hidden">
              <RouterLink :to="latestPipelineRoute"
                ><PipelineStatusIcon :status="lastPipeline.status" size="1rem" />{{
                  $t('list_rows.open_latest_pipeline', { number: lastPipeline.number })
                }}</RouterLink
              >
            </DropdownMenuItem>
            <template v-if="recentPipelines.length">
              <DropdownMenuSeparator v-if="visibilityLabel" />
              <DropdownMenuLabel>{{ $t('list_rows.recent_pipelines') }}</DropdownMenuLabel>
              <DropdownMenuItem v-for="pipeline in recentPipelines" :key="pipeline.id" as-child>
                <RouterLink :to="{ name: 'repo-pipeline', params: { repoId: repo.id, pipelineId: pipeline.number } }">
                  <PipelineStatusIcon :status="pipeline.status" size="1rem" />{{ `#${pipeline.number}` }}
                  {{ statusLabels[pipeline.status] }}
                </RouterLink>
              </DropdownMenuItem>
              <DropdownMenuSeparator />
            </template>
            <DropdownMenuItem
              v-if="lastPipeline && lastPipeline.status !== 'blocked' && repoPermissions?.push"
              :disabled="isRerunning"
              @select="rerunPipeline"
            >
              <Icon
                :name="isRerunning ? 'spinner' : 'ph:arrow-counter-clockwise'"
                :class="{ 'animate-spin': isRerunning }"
                class="size-4"
              />{{ $t('repo.pipeline.rerun_latest') }}
            </DropdownMenuItem>
            <DropdownMenuItem v-if="canPin || isPinned" @select="emit('togglePin')">
              <Icon :name="isPinned ? 'ph:push-pin' : 'ph:push-pin-slash'" class="size-4" />{{
                isPinned ? $t('repo.unpin') : $t('repo.pin')
              }}
            </DropdownMenuItem>
            <DropdownMenuItem v-if="canHide" :disabled="isHiding" @select="toggleHidden">
              <Icon
                :name="isHiding ? 'spinner' : repo.hidden ? 'ph:eye' : 'ph:eye-slash'"
                :class="{ 'animate-spin': isHiding }"
                class="size-4"
              />{{ repo.hidden ? $t('repo.show_in_list') : $t('repo.hide_from_list') }}
            </DropdownMenuItem>
            <DropdownMenuItem v-if="forge && repo.forge_url" as-child
              ><a :href="repo.forge_url" target="_blank" rel="noopener noreferrer">
                <Icon :name="getForgeIconName(forge)" class="size-4" />{{ $t('repo.open_in_forge') }}
              </a></DropdownMenuItem
            >
            <DropdownMenuItem
              v-if="repoPermissions?.admin"
              class="text-status-failure focus:text-status-failure"
              :disabled="isUpdating"
              @select="showDisableDialog = true"
            >
              <Icon name="ph:power" class="size-4" />{{ $t('repo.disable') }}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </ListItem>
    <PipelineCancelDialog
      v-if="lastPipeline"
      v-model:open="showCancelDialog"
      :pipeline-number="lastPipeline.number"
      :pending="isCanceling"
      @confirm="cancelLatestPipeline"
    />
    <Dialog v-model:open="showDisableDialog">
      <DialogContent
        ><DialogHeader
          ><DialogTitle>{{ $t('list_rows.disable_repo', { repo: repo.full_name }) }}</DialogTitle>
          <DialogDescription>{{ $t('list_rows.disable_description') }}</DialogDescription></DialogHeader
        >
        <DialogFooter
          ><Button variant="outline" :disabled="isUpdating" @click="showDisableDialog = false">{{
            $t('cancel')
          }}</Button>
          <Button variant="destructive" :disabled="isUpdating" @click="toggleRepoActive(false)"
            ><Icon v-if="isUpdating" name="spinner" class="animate-spin" />{{ $t('repo.disable') }}</Button
          ></DialogFooter
        >
      </DialogContent>
    </Dialog>
  </div>
</template>

<script lang="ts" setup>
import RecentRunRow from './RecentRunRow.vue';
import { findFirstFailedStep } from './pipeline/failed-step';
import { useListRowNavigation } from './pipeline/useListRowNavigation';
import { useIntersectionObserver } from '@vueuse/core';
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import ListItem from '~/components/atomic/ListItem.vue';
import PipelineCancelDialog from '~/components/repo/pipeline/PipelineCancelDialog.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import { HoverCard, HoverCardContent, HoverCardTrigger } from '~/components/ui/hover-card';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '~/components/ui/dialog';
import {
  normalizePipelineRef,
  pipelineStatusClasses,
  useListPipeline,
  usePipelineStatusLabels,
} from './pipeline/pipeline-status';
import useApiClient from '~/compositions/useApiClient';
import { useForges } from '~/compositions/useForges';
import useNotifications from '~/compositions/useNotifications';
import usePipeline from '~/compositions/usePipeline';
import { announce } from '~/lib/announce';
import type { Repo, Forge, Pipeline, RepoPermissions } from '~/lib/api/types';
import { RepoVisibility } from '~/lib/api/types';
import type { IconNames } from '~/components/atomic/Icon.types';
import { useRepoStore } from '~/store/repos';

const props = defineProps<{
  repo: Repo;
  isPinned?: boolean;
  canPin?: boolean;
  showDragHandle?: boolean;
  hideOwner?: boolean;
  // Set for repos on the user's own list, which the user can remove from it.
  canHide?: boolean;
}>();

const emit = defineEmits<{
  togglePin: [];
}>();

const { t } = useI18n();
const statusLabels = usePipelineStatusLabels();
const apiClient = useApiClient();
const notifications = useNotifications();
const repoStore = useRepoStore();
const showDisableDialog = ref(false);
const isUpdating = ref(false);
const recentPipelines = ref<Pipeline[]>([]);
const repoPermissions = ref<RepoPermissions | null>(null);
const isRerunning = ref(false);
const isCanceling = ref(false);
const showCancelDialog = ref(false);
const isHiding = ref(false);

// Use global forge data
const { getForgeById } = useForges();
const forge = computed(() => getForgeById(props.repo.forge_id));

// Map forge types to local icon names, with special handling for known instances
function getForgeIconName(forge: Forge): IconNames {
  // Check for specific forge instances by URL
  if (forge.url.toLowerCase().includes('codeberg')) {
    return 'codeberg';
  }
  if (forge.url.toLowerCase().includes('codefloe')) {
    return 'codefloe';
  }
  // Fall back to forge type
  const typeToIcon: Record<string, IconNames> = {
    github: 'github',
    gitlab: 'gitlab',
    gitea: 'gitea',
    forgejo: 'forgejo',
    bitbucket: 'bitbucket',
    'bitbucket-dc': 'bitbucket',
    addon: 'repo',
  };
  return typeToIcon[forge.type] || 'repo';
}

async function toggleRepoActive(checked: boolean) {
  if (checked || isUpdating.value) return;
  isUpdating.value = true;
  try {
    await apiClient.deleteRepo(props.repo.id, false);
    showDisableDialog.value = false;
    repoStore.setRepoActive(props.repo, false);
    announce(t('repo.settings.actions.disable.notify_text_success'));
  } catch {
    notifications.notify({ title: t('notify_title_error'), type: 'error' });
  } finally {
    isUpdating.value = false;
  }
}

async function toggleHidden() {
  if (isHiding.value) return;
  const hidden = !props.repo.hidden;
  isHiding.value = true;
  try {
    await repoStore.setRepoHidden(props.repo, hidden);
    notifications.notify({
      title: hidden
        ? t('repositories.hidden_notify', { repo: props.repo.full_name })
        : t('repositories.shown_notify', { repo: props.repo.full_name }),
      type: 'success',
    });
  } catch {
    notifications.notify({ title: t('notify_title_error'), type: 'error' });
  } finally {
    isHiding.value = false;
  }
}

const lastPipeline = computed(() => props.repo.last_pipeline);
const failed = computed(() => ['failure', 'error'].includes(lastPipeline.value?.status ?? ''));
const canCancel = computed(
  () =>
    !!repoPermissions.value?.push &&
    ['pending', 'preparing', 'running', 'started'].includes(lastPipeline.value?.status ?? ''),
);
const refIcon = computed<IconNames>(() => {
  const event = lastPipeline.value?.event ?? '';
  if (event.startsWith('pull_request')) return 'pull-request';
  if (event === 'tag' || event === 'release') return 'tag';
  return 'branch';
});
const visibilityLabel = computed(() => {
  if (props.repo.visibility === RepoVisibility.Private) return t('repo.visibility.private.private');
  if (props.repo.visibility === RepoVisibility.Internal) return t('repo.visibility.internal.internal');
  return '';
});
const rowLabel = computed(() =>
  failed.value
    ? t('list_rows.open_failed_repo_pipeline', {
        repo: props.repo.full_name,
        number: lastPipeline.value?.number,
        status: statusLabels.value[lastPipeline.value!.status],
      })
    : t('list_rows.open_repo', {
        repo: props.repo.full_name,
        status: lastPipeline.value ? statusLabels.value[lastPipeline.value.status] : t('repo.pipeline.no_pipelines'),
      }),
);
const failureSummary = computed(() => {
  const run = lastPipeline.value;
  if (!run || !['failure', 'error'].includes(run.status)) return '';
  const step = findFirstFailedStep(run);
  return step ? t('repo.pipeline.step_failed_with_code', { step: step.name, exitCode: step.exit_code }) : '';
});
const repoRoute = computed(() => ({ name: 'repo', params: { repoId: props.repo.id } }));
const latestPipelineRoute = computed(() => ({
  name: 'repo-pipeline',
  params: { repoId: props.repo.id, pipelineId: lastPipeline.value?.number },
}));
const { shortMessage, created, prettyRef } = usePipeline(lastPipeline);
const pipelineRef = computed(() =>
  normalizePipelineRef(
    lastPipeline.value?.event?.startsWith('pull_request')
      ? lastPipeline.value.branch || prettyRef.value
      : prettyRef.value,
  ),
);
const { relativeAge, compactDuration } = useListPipeline(lastPipeline);

// Lazy-load the user's permissions and the last 5 pipelines only when the card
// scrolls into view. The repo list endpoints carry no permissions, so actions
// stay hidden until the lookup confirms the user may run them.
const cardRef = ref<HTMLElement | null>(null);
useListRowNavigation(cardRef);
const cardDataLoaded = ref(false);

const { stop: stopObserver } = useIntersectionObserver(
  cardRef,
  async ([{ isIntersecting }]) => {
    if (isIntersecting && !cardDataLoaded.value) {
      cardDataLoaded.value = true;
      stopObserver();
      repoPermissions.value = await repoStore.loadRepoPermissions(props.repo.id);
      try {
        const pipelines = await apiClient.getPipelineList(props.repo.id, { perPage: 5 }, { silent: true });
        recentPipelines.value = pipelines || [];
      } catch {
        // Silently fail - the card still shows the last pipeline from the repo object
      }
    }
  },
  { threshold: 0.1 },
);

async function cancelLatestPipeline() {
  const last = lastPipeline.value;
  if (!last || isCanceling.value) return;
  isCanceling.value = true;
  try {
    await apiClient.cancelPipeline(props.repo.id, last.number);
    showCancelDialog.value = false;
    announce(t('repo.pipeline.actions.notify_text_cancel_success'));
  } catch {
    notifications.notify({ title: t('notify_title_error'), type: 'error' });
  } finally {
    isCanceling.value = false;
  }
}

async function rerunPipeline() {
  const last = lastPipeline.value;
  if (!last || isRerunning.value) return;

  isRerunning.value = true;
  try {
    await apiClient.restartPipeline(props.repo.id, last.number.toString());
    notifications.notify({ title: t('repo.pipeline.rerun_success'), type: 'success' });
    // Refresh the pipeline list
    const pipelines = await apiClient.getPipelineList(props.repo.id, { perPage: 5 });
    recentPipelines.value = pipelines || [];
  } catch {
    notifications.notify({
      title: t('repo.pipeline.rerun_failed'),
      type: 'error',
    });
  } finally {
    isRerunning.value = false;
  }
}
</script>

<style scoped>
/* Two lines per repository: its name, then the latest run's state, number and title.
   The run's ref, duration and age take aligned columns on wide screens and a third line below that. */
.repo-row {
  display: grid;
  grid-template-columns: 2rem minmax(0, 1fr) auto;
  grid-template-areas:
    'status title actions'
    'status run actions'
    'status facts actions';
  column-gap: 0.75rem;
  row-gap: 0.125rem;
  align-items: center;
}
.repo-status-cell {
  grid-area: status;
  align-self: start;
  padding-top: 0.2rem;
}
.repo-title {
  grid-area: title;
}
.repo-run {
  grid-area: run;
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
.repo-facts {
  grid-area: facts;
  display: flex;
  align-items: center;
  gap: 0.75rem;
}
.row-actions {
  grid-area: actions;
}
.repo-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.repo-status {
  margin: -0.25rem;
  padding: 0.25rem;
}
.repo-ref,
.repo-duration,
.repo-age {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  white-space: nowrap;
}
.repo-ref {
  max-width: 14rem;
}
@media (min-width: 1100px) {
  .repo-row {
    grid-template-columns: 2rem minmax(0, 1fr) auto 7rem;
    grid-template-areas:
      'status title facts actions'
      'status run facts actions';
  }
  .repo-facts {
    display: grid;
    grid-template-columns: 12rem 5.5rem 6.5rem;
    column-gap: 1rem;
  }
}
@media (max-width: 639px) {
  /* The actions share the name's line, which has room to spare, so the run and its facts keep the full width. */
  .repo-row {
    grid-template-areas:
      'status title actions'
      'status run run'
      'status facts facts';
    grid-template-columns: 1.5rem minmax(0, 1fr) auto;
    column-gap: 0.5rem;
    padding-left: 0.25rem !important;
  }
  .repo-name {
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .repo-facts {
    gap: 0.5rem;
  }
  .repo-cancel {
    height: 1.5rem;
    padding-inline: 0.5rem;
    font-size: 0.8125rem;
  }
  .row-menu {
    height: 1.5rem;
  }
  .repo-ref {
    min-width: 0;
    flex: 0 1 auto;
  }
  /* The whole row is one target; the overflow menu carries the other destinations. */
  .repo-status,
  .repo-name:not(.primary-link),
  .repo-commit:not(.primary-link) {
    pointer-events: none;
  }
}

.primary-link::after {
  content: '';
  position: absolute;
  inset: 0;
}
@media (hover: hover) and (pointer: fine) {
  .row-menu {
    opacity: 0;
  }
  .repo-row:hover .row-menu,
  .repo-row:focus-within .row-menu,
  [data-list-row]:focus .row-menu,
  .repo-row:has([data-state='open'], [aria-busy='true']) .row-menu {
    opacity: 1;
  }
}
</style>

<style scoped>
[data-list-row]:focus-visible {
  outline: none;
}
[data-list-row]:focus-visible .repo-row {
  outline: 2px solid var(--ring);
  outline-offset: -2px;
}
@media (pointer: coarse) {
  .repo-row {
    min-height: 64px;
  }
  /* Compact controls keep a finger-sized target without making the line taller. */
  .row-menu,
  .repo-cancel {
    min-height: 0;
    min-width: 0;
  }
  .row-menu::after,
  .repo-cancel::after {
    content: '';
    position: absolute;
    inset: -0.5rem -0.25rem;
  }
}
</style>
