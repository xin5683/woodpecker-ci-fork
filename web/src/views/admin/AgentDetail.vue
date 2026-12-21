<template>
  <NotFound
    v-if="notFound"
    :title="$t('not_found.agent_title')"
    :description="$t('not_found.agent_description')"
    :back-to="{ name: 'agents' }"
    :back-label="$t('admin.settings.agents.back_to_agents')"
  />
  <div v-else-if="loadError" class="w-full p-4">
    <ErrorState page :error="loadError" @retry="loadAgent" />
  </div>
  <PageSkeleton v-else-if="!agent">
    <template #tabs><PageTabsSkeleton :widths="[32, 42, 34]" /></template>
  </PageSkeleton>
  <!-- Only the logs viewer sizes itself to the page, the other tabs scroll with it. -->
  <Scaffold v-else :go-back="goBack" :fluid-content="activeTab === 'logs'" :description="agentMeta">
    <template #breadcrumb>
      <PageBreadcrumb :items="[{ label: $t('admin.settings.agents.agents'), to: { name: 'agents' } }]" />
    </template>
    <template #title>
      <span class="min-w-0 truncate" :title="getAgentDisplayName(agent)">{{ getAgentDisplayName(agent) }}</span>
    </template>
    <template #titleSuffix>
      <AgentStatus :agent="agent" />
      <UiBadge v-if="agent.restart_requested" variant="secondary" data-testid="agent-restart-pending">
        {{ $t('admin.settings.agents.restart.pending') }}
      </UiBadge>
      <UiBadge
        v-else-if="agent.restart_queued"
        variant="secondary"
        :title="$t('admin.settings.agents.restart.queued_hint')"
        data-testid="agent-restart-queued"
      >
        {{ $t('admin.settings.agents.restart.queued') }}
      </UiBadge>
    </template>
    <template v-if="can('agents:write')" #headerActions>
      <AgentRestartAction :agent="agent" @updated="agent = $event" />
    </template>
    <template #tabs>
      <AgentDetailTabs :active="activeTab" :tasks-count="tasks?.length ?? agent.running_workflows" />
    </template>

    <AgentDetailInfo v-if="activeTab === 'info'" :agent="agent" />

    <template v-else-if="activeTab === 'tasks'">
      <div class="mb-4 flex items-center gap-2">
        <!-- Running | History toggle -->
        <div class="inline-flex rounded-md border p-0.5">
          <Button :variant="tasksMode === 'running' ? 'default' : 'ghost'" size="sm" @click="tasksMode = 'running'">
            {{ $t('admin.settings.agents.tasks_running') }}
          </Button>
          <Button :variant="tasksMode === 'history' ? 'default' : 'ghost'" size="sm" @click="tasksMode = 'history'">
            {{ $t('admin.settings.agents.tasks_history') }}
          </Button>
        </div>
        <div class="flex-1" />
        <Button
          variant="outline"
          size="sm"
          :disabled="tasksMode === 'running' ? tasksLoading : workflowsLoading"
          @click="tasksMode === 'running' ? loadTasks() : loadWorkflows(true)"
        >
          <Icon
            name="ph:arrow-clockwise"
            class="h-4 w-4"
            :class="{ 'animate-spin': tasksMode === 'running' ? tasksLoading : workflowsLoading }"
          />
        </Button>
      </div>

      <!-- Running tasks -->
      <template v-if="tasksMode === 'running'">
        <QueueTaskList
          v-if="tasksWithStatus.length > 0"
          :tasks="tasksWithStatus"
          :get-status-color="() => 'bg-status-running'"
          :get-status-label="() => $t('admin.settings.queue.running')"
          :get-status-badge-variant="() => 'default'"
          :time-ago="date.timeAgo"
          :pretty-duration="date.prettyDuration"
        />
        <EmptyState v-else-if="!tasksLoading" icon="list" :title="$t('admin.settings.agents.tasks_empty')" />
        <div v-else class="flex items-center justify-center py-12 text-muted-foreground">
          <Icon name="loading" class="h-6 w-6 animate-spin" />
        </div>
      </template>

      <!-- Historic workflows -->
      <template v-else>
        <AgentWorkflowList
          v-if="workflows.length > 0"
          :workflows="workflows"
          :time-ago="date.timeAgo"
          :pretty-duration="date.prettyDuration"
        />
        <EmptyState v-else-if="!workflowsLoading" icon="list" :title="$t('admin.settings.agents.workflows_empty')" />

        <div v-if="workflowsLoading" class="flex items-center justify-center py-6 text-muted-foreground">
          <Icon name="loading" class="h-6 w-6 animate-spin" />
        </div>
        <div v-else-if="workflowsHasMore" class="mt-4 flex justify-center">
          <Button variant="outline" size="sm" @click="loadWorkflows(false)">
            {{ $t('admin.settings.agents.workflows_load_more') }}
          </Button>
        </div>
      </template>
    </template>

    <div v-else class="flex min-h-0 flex-1 flex-col p-4">
      <ProcLogViewer source="agent" :source-id="id" />
    </div>
  </Scaffold>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';

import AgentWorkflowList from '~/components/admin/settings/agent/AgentWorkflowList.vue';
import QueueTaskList from '~/components/admin/settings/queue/QueueTaskList.vue';
import AgentDetailInfo from '~/components/agent/AgentDetailInfo.vue';
import AgentDetailTabs from '~/components/agent/AgentDetailTabs.vue';
import type { AgentDetailTab } from '~/components/agent/AgentDetailTabs.vue';
import AgentRestartAction from '~/components/agent/AgentRestartAction.vue';
import AgentStatus from '~/components/agent/AgentStatus.vue';
import Icon from '~/components/atomic/Icon.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import PageSkeleton from '~/components/layout/PageSkeleton.vue';
import PageTabsSkeleton from '~/components/layout/PageTabsSkeleton.vue';
import PageBreadcrumb from '~/components/layout/scaffold/PageBreadcrumb.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import ProcLogViewer from '~/components/log/ProcLogViewer.vue';
import { Badge as UiBadge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import useApiClient from '~/compositions/useApiClient';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useDate } from '~/compositions/useDate';
import useNotifications from '~/compositions/useNotifications';
import usePermissions from '~/compositions/usePermissions';
import { useRouteBack } from '~/compositions/useRouteBack';
import { getAgentDisplayName } from '~/lib/agent-utils';
import { isNotFoundError } from '~/lib/api/error-title';
import type { Agent, AgentWorkflow, Task } from '~/lib/api/types';
import NotFound from '~/views/NotFound.vue';

const route = useRoute();
const apiClient = useApiClient();
const date = useDate();
const notifications = useNotifications();
const { can } = usePermissions();
const { t } = useI18n();
const id = Number(route.params.id);

const WORKFLOWS_PER_PAGE = 25;

// The tab lives in the URL, so a reload or a shared link lands on it.
const activeTab = computed<AgentDetailTab>(() => {
  const { tab } = route.query;
  return tab === 'tasks' || tab === 'logs' ? tab : 'info';
});
const tasksMode = ref<'running' | 'history'>('running');
const agent = ref<Agent | null>(null);
const tasks = ref<Task[]>();
const tasksLoading = ref(false);
const workflows = ref<AgentWorkflow[]>([]);
const workflowsLoaded = ref(false);
const workflowsLoading = ref(false);
const workflowsPage = ref(0);
const workflowsHasMore = ref(false);

const tasksWithStatus = computed(() => (tasks.value ?? []).map((task) => ({ ...task, status: 'running' as const })));

function notifyError(err: unknown) {
  notifications.notify({
    title: t('notify_title_error'),
    text: err instanceof Error ? err.message : String(err),
    type: 'error',
  });
}

async function loadTasks() {
  tasksLoading.value = true;
  try {
    tasks.value = (await apiClient.getAgentTasks(id)) ?? [];
  } catch (err) {
    notifyError(err);
  } finally {
    tasksLoading.value = false;
  }
}

// loadWorkflows fetches a page of historic workflows. Pass reset=true to start
// over from the first page (e.g. on manual refresh); otherwise it appends the
// next page for the "Load more" button.
async function loadWorkflows(reset: boolean) {
  if (workflowsLoading.value) {
    return;
  }
  workflowsLoading.value = true;
  const page = reset ? 1 : workflowsPage.value + 1;
  try {
    const batch = (await apiClient.getAgentWorkflows(id, { page, perPage: WORKFLOWS_PER_PAGE })) ?? [];
    workflows.value = reset ? batch : [...workflows.value, ...batch];
    workflowsPage.value = page;
    workflowsHasMore.value = batch.length === WORKFLOWS_PER_PAGE;
    workflowsLoaded.value = true;
  } catch (err) {
    notifyError(err);
  } finally {
    workflowsLoading.value = false;
  }
}

// Waits for the agent, as a link can land directly on the tasks of one that does not exist.
watch(
  () => (agent.value ? activeTab.value : undefined),
  (tab) => {
    if (tab === 'tasks' && tasks.value === undefined) {
      loadTasks();
    }
  },
);

watch(tasksMode, (mode) => {
  if (mode === 'history' && !workflowsLoaded.value) {
    loadWorkflows(true);
  }
});

const loadError = ref<unknown>();
const notFound = computed(() => Number.isNaN(id) || isNotFoundError(loadError.value));
const agentMeta = computed(() => [agent.value?.platform, agent.value?.backend].filter(Boolean).join(' • '));

async function loadAgent() {
  loadError.value = undefined;
  if (Number.isNaN(id)) {
    return;
  }
  try {
    agent.value = await apiClient.getAgent(id, { silent: true });
  } catch (error) {
    loadError.value = error;
  }
}

onMounted(loadAgent);

const goBack = useRouteBack({ name: 'agents' });

useCrowTitle(
  computed(() => [agent.value ? getAgentDisplayName(agent.value) : t('loading'), t('admin.settings.agents.agents')]),
);
</script>
