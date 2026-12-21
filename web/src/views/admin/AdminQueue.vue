<template>
  <Settings :title="$t('admin.settings.queue.queue')">
    <template v-if="queueInfo" #titleBadge>
      <UiBadge :variant="health.variant" data-testid="queue-health">{{ health.label }}</UiBadge>
    </template>
    <template #headerActions>
      <div v-if="queueInfo && can('queue:write')" class="flex items-center gap-2">
        <Button v-if="queueInfo.paused" variant="default" size="sm" :disabled="isResuming" @click="resumeQueue">
          <Icon :name="isResuming ? 'spinner' : 'play'" class="mr-2 h-4 w-4" :class="{ 'animate-spin': isResuming }" />
          {{ $t('admin.settings.queue.resume') }}
        </Button>
        <Button v-else variant="outline" size="sm" @click="pauseDialogOpen = true">
          <Icon name="pause" class="mr-2 h-4 w-4" />
          {{ $t('admin.settings.queue.pause') }}
        </Button>
      </div>
    </template>

    <div class="flex flex-col gap-4">
      <PageState
        v-if="!queueInfo"
        :loading="!loadError"
        :error="loadError"
        empty
        :error-title="$t('admin.settings.queue.load_failed')"
        @retry="loadQueueInfo"
      />
      <template v-else>
        <ErrorState
          v-if="loadError"
          compact
          :error="loadError"
          :title="$t('admin.settings.queue.load_failed')"
          @retry="loadQueueInfo"
        />

        <p
          v-if="queueInfo.paused"
          class="flex items-center gap-2 rounded-md border border-status-warning/50 bg-tint-warning p-3 text-sm"
          data-testid="queue-paused"
        >
          <Icon name="pause" class="size-4 shrink-0 text-status-warning" />
          {{ $t('admin.settings.queue.paused_notice') }}
        </p>

        <Tabs v-model="activeTab" class="@container w-full">
          <TabsList class="grid w-full grid-cols-3 gap-1 @xl:grid-cols-5">
            <TabsTrigger v-for="tab in tabs" :key="tab.value" :value="tab.value" class="justify-start">
              <StatTile
                class="items-start px-1"
                :label="tab.label"
                :value="tab.display ?? tab.count"
                :value-class="tab.count > 0 ? tab.valueClass : 'text-muted-foreground'"
              />
            </TabsTrigger>
          </TabsList>

          <QueueBacklogChart class="mt-3" />

          <div class="mt-4 flex flex-col gap-3">
            <div v-if="activeCause" class="flex flex-wrap items-center gap-x-3 gap-y-1">
              <Button variant="ghost" size="sm" class="h-8" @click="activeCauseKey = undefined">
                <Icon name="back" class="mr-1 size-4" />
                {{ $t('admin.settings.queue.all_causes') }}
              </Button>
              <span class="min-w-0 flex-1 basis-56 text-sm font-medium wrap-anywhere">
                {{ describeCause(activeCause) }}
              </span>
              <Button v-for="agent in causeAgents" :key="agent.id" as-child variant="outline" size="sm" class="h-8">
                <router-link :to="{ name: 'admin-agent-detail', params: { id: agent.id } }">{{
                  agent.name
                }}</router-link>
              </Button>
              <Button v-if="activeCause.kind === 'no_agent'" as-child variant="outline" size="sm" class="h-8">
                <router-link :to="{ name: 'agents' }">{{ $t('admin.settings.queue.open_agents') }}</router-link>
              </Button>
            </div>

            <ListToolbar
              v-if="showsTaskList && tasks.length > 0"
              v-model:search="searchQuery"
              :search-placeholder="$t('admin.settings.queue.search')"
            >
              <template #view>
                <Button
                  v-if="selectedTaskIds.size > 0"
                  variant="destructive-outline"
                  size="sm"
                  class="h-8"
                  :disabled="batchCanceling"
                  @click="batchCancelOpen = true"
                >
                  <Icon v-if="batchCanceling" name="spinner" class="mr-1.5 h-4 w-4 animate-spin" />
                  <Icon v-else name="close" class="mr-1.5 h-4 w-4" />
                  {{ $t('admin.settings.queue.cancel_selected') }}
                  <UiBadge variant="outline" class="ml-1">{{ selectedTaskIds.size }}</UiBadge>
                </Button>
                <SortMenu
                  :model-value="sortBy"
                  :options="sortOptions"
                  :descending="sortDesc"
                  @update:model-value="sortBy = $event as QueueSort"
                  @update:descending="sortDesc = $event"
                />
              </template>
            </ListToolbar>

            <TabsContent :value="activeTab">
              <QueueAgents v-if="activeTab === 'agents'" :agents="queueInfo.agents ?? []" />
              <QueueCauses
                v-else-if="activeTab === 'stuck' && !activeCause && causes.length > 0"
                :causes="causes"
                :describe="describeCause"
                @show="showCause"
              />
              <template v-else-if="activeTabTasks.length > 0">
                <!-- The table header holds this on wider screens; a phone stacks the rows and hides it -->
                <label v-if="canWrite" class="mb-2 flex min-h-11 items-center gap-2 px-3 text-sm md:hidden">
                  <Checkbox
                    :checked="allSelected ? true : selectedTaskIds.size > 0 ? 'indeterminate' : false"
                    :disabled="batchCanceling"
                    @update:checked="(checked: boolean | 'indeterminate') => selectAll(checked === true)"
                  />
                  {{ $t('admin.settings.queue.select_all') }}
                </label>
                <TaskTable
                  :tasks="visibleTasks"
                  :time-heading="
                    activeTab === 'running'
                      ? $t('admin.settings.queue.running_for')
                      : $t('admin.settings.queue.waiting_since')
                  "
                  :reason-heading="
                    activeTab === 'running' ? $t('admin.settings.queue.sort.agent') : $t('admin.settings.queue.state')
                  "
                  :reason="taskReason"
                  :hide-reason="activeCause !== undefined"
                  :elapsed="taskElapsed"
                  :time-ago="timeAgo"
                  :agent-exists="agentExists"
                  :cancelable="canWrite"
                  :canceling-task-id="cancelingTaskId"
                  :selectable="canWrite"
                  :selection-disabled="batchCanceling"
                  :selected-ids="selectedTaskIds"
                  :all-selected="allSelected"
                  @cancel="taskToCancel = $event"
                  @select="toggleSelected"
                  @select-all="selectAll"
                />
                <div v-if="hiddenTaskCount > 0" class="mt-3 flex justify-center">
                  <Button variant="outline" size="sm" @click="visibleLimit += TASK_PAGE_SIZE">
                    {{ $t('admin.settings.queue.show_more', { count: hiddenTaskCount }) }}
                  </Button>
                </div>
              </template>
              <ZeroResults v-else-if="searchQuery || activeCause" @clear="clearQueueFilters" />
              <EmptyState
                v-else-if="tasks.length === 0"
                icon="tasks"
                :title="$t('admin.settings.queue.no_tasks')"
                :description="$t('admin.settings.queue.no_tasks_desc')"
              />
              <EmptyState v-else icon="list" :title="activeTabEmpty" />
            </TabsContent>
          </div>
        </Tabs>
      </template>
    </div>
  </Settings>

  <AlertDialog :open="pauseDialogOpen" @update:open="onPauseDialogOpenChange">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>{{ $t('admin.settings.queue.pause_confirm_title') }}</AlertDialogTitle>
        <AlertDialogDescription>{{ $t('admin.settings.queue.pause_confirm_desc') }}</AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel :disabled="isPausing">{{ $t('cancel') }}</AlertDialogCancel>
        <Button variant="destructive" :disabled="isPausing" @click="pauseQueue">
          <Icon v-if="isPausing" name="spinner" class="h-4 w-4 animate-spin" />
          {{ $t('admin.settings.queue.pause') }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>

  <AlertDialog :open="batchCancelOpen" @update:open="onBatchCancelDialogOpenChange">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>
          {{ $t('admin.settings.queue.cancel_selected_title', { count: selectedTaskIds.size }) }}
        </AlertDialogTitle>
        <AlertDialogDescription>{{ $t('admin.settings.queue.cancel_selected_desc') }}</AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel :disabled="batchCanceling">{{ $t('cancel') }}</AlertDialogCancel>
        <Button variant="destructive" :disabled="batchCanceling" @click="cancelSelectedTasks">
          <Icon v-if="batchCanceling" name="spinner" class="mr-1.5 h-4 w-4 animate-spin" />
          {{ $t('admin.settings.queue.cancel_selected') }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>

  <AlertDialog :open="taskToCancel !== undefined" @update:open="onCancelDialogOpenChange">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>{{ $t('admin.settings.queue.cancel_confirm_title') }}</AlertDialogTitle>
        <AlertDialogDescription>
          {{ $t('admin.settings.queue.cancel_confirm_desc', { name: taskToCancel?.name }) }}
        </AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel :disabled="cancelingTaskId !== undefined">{{ $t('cancel') }}</AlertDialogCancel>
        <Button variant="destructive" :disabled="cancelingTaskId !== undefined" @click="cancelTask">
          <Icon v-if="cancelingTaskId !== undefined" name="spinner" class="mr-1.5 h-4 w-4 animate-spin" />
          {{ $t('admin.settings.queue.cancel_task') }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>

<script lang="ts" setup>
import { useDocumentVisibility, useTimeoutPoll } from '@vueuse/core';
import QueueAgents from '~/components/admin/settings/queue/QueueAgents.vue';
import QueueBacklogChart from '~/components/admin/settings/queue/QueueBacklogChart.vue';
import QueueCauses from '~/components/admin/settings/queue/QueueCauses.vue';
import TaskTable from '~/components/admin/settings/queue/QueueTaskTable.vue';
import Icon from '~/components/atomic/Icon.vue';
import Settings from '~/components/layout/Settings.vue';
import ZeroResults from '~/components/layout/ZeroResults.vue';
import SortMenu from '~/components/layout/SortMenu.vue';
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';
import { Badge as UiBadge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import { Checkbox } from '~/components/ui/checkbox';

import { Tabs, TabsContent, TabsList, TabsTrigger } from '~/components/ui/tabs';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useDate } from '~/compositions/useDate';
import useNotifications from '~/compositions/useNotifications';
import usePermissions from '~/compositions/usePermissions';
import { announce } from '~/lib/announce';
import type { QueueInfo } from '~/lib/api/types';
import {
  compareQueueTasks,
  formatLabels,
  hasQueueCause,
  inBatches,
  matchesQueueSearch,
  queueCauses,
} from '~/lib/queue';
import type { QueueCause, QueueSort, QueueTask, QueueTaskStatus } from '~/lib/queue';
import EmptyState from '~/components/layout/EmptyState.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import PageState from '~/components/layout/PageState.vue';
import StatTile from '~/components/layout/StatTile.vue';
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import { useI18n } from 'vue-i18n';

type QueueTab = QueueTaskStatus | 'stuck' | 'agents';

const TRAILING_ZERO_PART = / 0\D*$/;
const POLL_INTERVAL_MS = 5000;
const TASK_PAGE_SIZE = 100;
// The server takes at most this many tasks per cancel request.
const CANCEL_BATCH_SIZE = 500;

const apiClient = useApiClient();
const { can } = usePermissions();
const notifications = useNotifications();
const { timeAgo, prettyDuration } = useDate();
const { t } = useI18n();

const queueInfo = shallowRef<QueueInfo>();
const searchQuery = ref('');
const activeTab = ref<QueueTab>('running');
const activeCauseKey = ref<string>();
const sortBy = ref<QueueSort>('time');
const sortDesc = ref(false);
const visibleLimit = ref(TASK_PAGE_SIZE);
const taskToCancel = ref<QueueTask>();
const cancelingTaskId = ref<string>();
const selectedTaskIds = ref(new Set<string>());
const batchCancelOpen = ref(false);
const batchCanceling = ref(false);

const canWrite = computed(() => can('queue:write'));

function withStatus(list: QueueInfo['running'] | undefined, status: QueueTaskStatus): QueueTask[] {
  return (list ?? []).map((task) => ({ ...task, status }));
}

const runningTasks = computed(() => withStatus(queueInfo.value?.running, 'running'));
const pendingTasks = computed(() => withStatus(queueInfo.value?.pending, 'pending'));
const waitingTasks = computed(() => withStatus(queueInfo.value?.waiting_on_deps, 'waiting_on_deps'));
const queuedTasks = computed(() => [...pendingTasks.value, ...waitingTasks.value]);
const tasks = computed(() => [...runningTasks.value, ...queuedTasks.value]);
// Queued tasks that will not start by waiting, whether or not the age threshold has passed.
const stuckTasks = computed(() => queuedTasks.value.filter(hasQueueCause));

const causes = computed(() => queueCauses(queuedTasks.value));
const sortOptions = computed(() => [
  { value: 'time', text: t('admin.settings.queue.sort.time') },
  { value: 'name', text: t('admin.settings.queue.sort.name') },
  { value: 'repo', text: t('admin.settings.queue.sort.repo') },
  { value: 'agent', text: t('admin.settings.queue.sort.agent') },
]);

function clearQueueFilters() {
  searchQuery.value = '';
  activeCauseKey.value = undefined;
}

const activeCause = computed(() => causes.value.find((cause) => cause.key === activeCauseKey.value));

// A threshold is a round number, so "30m 0s" would only add noise.
const stuckThresholdLabel = computed(() =>
  queueInfo.value?.stuck_threshold
    ? prettyDuration(queueInfo.value.stuck_threshold * 1000).replace(TRAILING_ZERO_PART, '')
    : '',
);

const freeSlots = computed(() => queueInfo.value?.stats.worker_count ?? 0);
const totalSlots = computed(() => freeSlots.value + (queueInfo.value?.stats.running_count ?? 0));

const tabs = computed<{ value: QueueTab; label: string; count: number; display?: string; valueClass: string }[]>(() => [
  {
    value: 'running' as const,
    label: t('admin.settings.queue.running'),
    count: runningTasks.value.length,
    valueClass: 'text-status-running',
  },
  {
    value: 'pending' as const,
    label: t('admin.settings.queue.pending'),
    count: pendingTasks.value.length,
    valueClass: 'text-foreground',
  },
  {
    value: 'waiting_on_deps' as const,
    label: t('admin.settings.queue.waiting'),
    count: waitingTasks.value.length,
    valueClass: 'text-status-warning',
  },
  {
    value: 'stuck' as const,
    label: t('admin.settings.queue.stuck'),
    count: stuckTasks.value.length,
    valueClass: 'text-status-failure',
  },
  {
    value: 'agents' as const,
    label: t('admin.settings.queue.free_slots'),
    count: freeSlots.value,
    display: t('admin.settings.queue.agent_load', { used: freeSlots.value, total: totalSlots.value }),
    valueClass: 'text-foreground',
  },
]);

const tasksByTab = computed<Record<QueueTab, QueueTask[]>>(() => ({
  running: runningTasks.value,
  pending: pendingTasks.value,
  waiting_on_deps: waitingTasks.value,
  stuck: stuckTasks.value,
  agents: [],
}));

const showsTaskList = computed(
  () => activeTab.value !== 'agents' && (activeTab.value !== 'stuck' || activeCause.value !== undefined),
);

const activeTabEmpty = computed(
  () =>
    ({
      running: t('admin.settings.queue.no_running'),
      pending: t('admin.settings.queue.no_pending'),
      waiting_on_deps: t('admin.settings.queue.no_waiting'),
      stuck: t('admin.settings.queue.no_stuck'),
      agents: '',
    })[activeTab.value],
);

const activeTabTasks = computed(() => {
  const cause = activeCause.value;
  const query = searchQuery.value;
  const direction = sortDesc.value ? -1 : 1;
  return tasksByTab.value[activeTab.value]
    .filter((task) => (!cause || cause.taskIds.has(task.id)) && (!query || matchesQueueSearch(task, query)))
    .toSorted((a, b) => direction * compareQueueTasks(sortBy.value, a, b));
});

// A long queue renders in pages, as every row is rendered again on each refresh.
const visibleTasks = computed(() => activeTabTasks.value.slice(0, visibleLimit.value));
const hiddenTaskCount = computed(() => activeTabTasks.value.length - visibleTasks.value.length);

const health = computed(() => {
  if (queueInfo.value?.paused) {
    return { label: t('admin.settings.queue.health.paused'), variant: 'warning' as const };
  }
  if (causes.value.length > 0) {
    return { label: t('admin.settings.queue.health.attention'), variant: 'destructive' as const };
  }
  if (pendingTasks.value.some((task) => task.placement)) {
    return { label: t('admin.settings.queue.health.busy'), variant: 'running' as const };
  }
  return { label: t('admin.settings.queue.health.healthy'), variant: 'success' as const };
});

function joinNames(names: string[], more: number): string {
  const joined = names.join(', ');
  return more > 0 ? t('admin.settings.queue.and_more', { names: joined, count: more }) : joined;
}

function describeCause(cause: QueueCause): string {
  const agents = joinNames(cause.agents, cause.moreAgents);
  switch (cause.kind) {
    case 'no_agent':
      return t('admin.settings.queue.placement.no_agent', { labels: cause.labels.join(', ') });
    case 'agents_offline':
      return t('admin.settings.queue.placement.agents_offline', { agents });
    case 'agents_disabled':
      return t('admin.settings.queue.placement.agents_disabled', { agents });
    case 'blocked':
      return t('admin.settings.queue.placement.blocked');
    default:
      return t('admin.settings.queue.stuck_reason.waited_too_long_title', { threshold: stuckThresholdLabel.value });
  }
}

// The names of the tasks this one still waits for, as the API lists their IDs.
const taskNames = computed(() => new Map(tasks.value.map((task) => [task.id, task.name])));

function openDependencies(task: QueueTask): string[] {
  return (task.dependencies ?? [])
    .filter((id) => !task.dep_status?.[id])
    .map((id) => taskNames.value.get(id))
    .filter((name) => name !== undefined);
}

function taskReason(task: QueueTask): string {
  if (task.awaiting_approval) return t('admin.settings.queue.awaiting_approval');
  if (task.stuck_reason === 'blocked') return t('admin.settings.queue.placement.blocked');

  const dependencies = openDependencies(task);
  if (dependencies.length > 0) return t('admin.settings.queue.waiting_on', { names: dependencies.join(', ') });

  const placement = task.placement;
  if (!placement) {
    return queueInfo.value?.paused ? t('admin.settings.queue.paused') : t('admin.settings.queue.placement.ready');
  }
  const agents = joinNames(placement.agents ?? [], placement.agent_count - (placement.agents?.length ?? 0));
  switch (placement.reason) {
    case 'no_agent':
      return t('admin.settings.queue.placement.no_agent', {
        labels: formatLabels(placement.missing_labels ?? {}).join(', '),
      });
    case 'agents_offline':
      return t('admin.settings.queue.placement.agents_offline', { agents });
    case 'agents_disabled':
      return t('admin.settings.queue.placement.agents_disabled', { agents });
    case 'agents_busy':
      return t('admin.settings.queue.placement.agents_busy', { count: placement.agent_count });
    case 'autoscaler':
      return t('admin.settings.queue.placement.autoscaler', { agents: placement.agents?.join(', ') ?? '' });
  }
}

function taskElapsed(task: QueueTask): string {
  const since = task.status === 'running' ? task.pipeline_started : task.pipeline_created;
  return since ? prettyDuration(Date.now() - since * 1000) : '';
}

const knownAgentIds = computed(() => new Set(queueInfo.value?.agents?.map((agent) => agent.id)));

function agentExists(task: QueueTask): boolean {
  return knownAgentIds.value.has(task.agent_id);
}

function showCause(cause: QueueCause) {
  activeCauseKey.value = cause.key;
}

const causeAgents = computed(() =>
  (queueInfo.value?.agents ?? []).filter((agent) => activeCause.value?.agents.includes(agent.name)),
);

const allSelected = computed(
  () => activeTabTasks.value.length > 0 && activeTabTasks.value.every((task) => selectedTaskIds.value.has(task.id)),
);

function toggleSelected(task: QueueTask, selected: boolean) {
  const next = new Set(selectedTaskIds.value);
  if (selected) {
    next.add(task.id);
  } else {
    next.delete(task.id);
  }
  selectedTaskIds.value = next;
}

function selectAll(selected: boolean) {
  selectedTaskIds.value = selected ? new Set(activeTabTasks.value.map((task) => task.id)) : new Set();
}

// A cause belongs to the Stuck tab it was opened on.
watch(activeTab, () => {
  activeCauseKey.value = undefined;
});

// Nothing is left to show once the cause is gone, for example after canceling its tasks.
watch(activeCause, (cause) => {
  if (!cause) activeCauseKey.value = undefined;
});

// Selection applies to the visible tab only, so switching tabs or narrowing
// the search drops tasks that are no longer shown.
watch([activeTab, searchQuery, activeCauseKey], () => {
  selectedTaskIds.value = new Set();
  visibleLimit.value = TASK_PAGE_SIZE;
});

// Drop tasks that left the queue since the last refresh.
watch(activeTabTasks, (visible) => {
  const ids = new Set(visible.map((task) => task.id));
  if ([...selectedTaskIds.value].some((id) => !ids.has(id))) {
    selectedTaskIds.value = new Set([...selectedTaskIds.value].filter((id) => ids.has(id)));
  }
});

const loadError = ref<unknown>();
let loadGeneration = 0;

// The page shows a failed load itself, so a failing server does not add a toast per poll.
// Only the latest load counts: an action's reload must not lose to an older poll.
async function loadQueueInfo() {
  loadGeneration += 1;
  const generation = loadGeneration;
  try {
    const info = await apiClient.getQueueInfo({ silent: true });
    if (generation === loadGeneration) {
      queueInfo.value = info;
      loadError.value = undefined;
    }
  } catch (error) {
    if (generation === loadGeneration) loadError.value = error;
  }
}

// Waits for each answer before it schedules the next, so a slow server gets no pile-up.
const poll = useTimeoutPoll(loadQueueInfo, POLL_INTERVAL_MS, { immediate: false });
const visibility = useDocumentVisibility();

// Nobody reads a hidden tab, so it stops polling and catches up when it is shown again.
watch(visibility, (state) => {
  if (state === 'visible') {
    loadQueueInfo();
    poll.resume();
  } else {
    poll.pause();
  }
});

const pauseDialogOpen = ref(false);

const { doSubmit: pauseQueue, isLoading: isPausing } = useAsyncAction(async () => {
  await apiClient.pauseQueue();
  pauseDialogOpen.value = false;
  await loadQueueInfo();
  announce(t('admin.settings.queue.notify_text_paused'));
});

function onPauseDialogOpenChange(open: boolean) {
  if (!isPausing.value) pauseDialogOpen.value = open;
}

const { doSubmit: resumeQueue, isLoading: isResuming } = useAsyncAction(async () => {
  await apiClient.resumeQueue();
  await loadQueueInfo();
  announce(t('admin.settings.queue.notify_text_resumed'));
});

function onCancelDialogOpenChange(open: boolean) {
  if (!open && cancelingTaskId.value === undefined) {
    taskToCancel.value = undefined;
  }
}

function onBatchCancelDialogOpenChange(open: boolean) {
  if (!open && !batchCanceling.value) {
    batchCancelOpen.value = false;
  }
}

async function cancelInBatches(ids: string[]) {
  let canceled = 0;
  const failed = new Set<string>();
  for (const batch of inBatches(ids, CANCEL_BATCH_SIZE)) {
    try {
      const result = await apiClient.cancelQueueTasks(batch);
      canceled += result.canceled;
      Object.keys(result.failed ?? {}).forEach((id) => failed.add(id));
    } catch {
      batch.forEach((id) => failed.add(id));
    }
  }
  return { canceled, failed };
}

async function cancelSelectedTasks() {
  const ids = [...selectedTaskIds.value];
  if (ids.length === 0 || batchCanceling.value) return;

  batchCanceling.value = true;
  try {
    const { canceled, failed } = await cancelInBatches(ids);
    selectedTaskIds.value = failed;
    batchCancelOpen.value = false;
    await loadQueueInfo();
    if (failed.size > 0) {
      notifications.notify({
        title: t('notify_title_error'),
        text: t('admin.settings.queue.notify_text_cancel_selected_partial', { canceled, failed: failed.size }),
        type: 'error',
      });
    } else {
      notifications.notify({
        title: t('admin.settings.queue.notify_text_cancel_selected_success', { count: canceled }),
        type: 'success',
      });
    }
  } finally {
    batchCanceling.value = false;
  }
}

async function cancelTask() {
  const task = taskToCancel.value;
  if (!task || cancelingTaskId.value !== undefined) return;

  cancelingTaskId.value = task.id;
  try {
    if (task.status === 'running') {
      await apiClient.cancelQueueTask(task.id);
    } else {
      const { failed } = await cancelInBatches([task.id]);
      if (failed.size > 0) throw new Error('cancel failed');
    }
    await loadQueueInfo();
    taskToCancel.value = undefined;
    notifications.notify({
      title: t('admin.settings.queue.notify_text_cancel_success', { name: task.name }),
      type: 'success',
    });
  } catch {
    notifications.notify({
      title: t('notify_title_error'),
      text: t('unknown_error'),
      type: 'error',
    });
  } finally {
    cancelingTaskId.value = undefined;
  }
}

// Opens on what needs a look, and leaves the choice to the operator from then on.
function pickFirstTab() {
  const first = (['stuck', 'running', 'pending', 'waiting_on_deps'] as const).find(
    (tab) => tasksByTab.value[tab].length > 0,
  );
  if (first) activeTab.value = first;
}

let unmounted = false;
onBeforeUnmount(() => {
  unmounted = true;
});

onMounted(async () => {
  await loadQueueInfo();
  // Leaving during the first load must not start a poll that nothing stops any more.
  if (unmounted) return;
  pickFirstTab();
  if (visibility.value !== 'hidden') poll.resume();
});

useCrowTitle(computed(() => [t('admin.settings.queue.queue'), t('admin.settings.settings')]));
</script>
