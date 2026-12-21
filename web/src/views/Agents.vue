<template>
  <div class="flex min-h-0 min-w-0 flex-1 flex-col">
    <Settings :title="$t('admin.settings.agents.agents')" :description="description">
      <template v-if="schedulingStrategy || autoRestartPolicy" #titleBadge>
        <Badge v-if="schedulingStrategy" variant="secondary">
          {{ $t('admin.settings.agents.scheduling_strategy', { strategy: schedulingStrategy }) }}
        </Badge>
        <Badge v-if="autoRestartPolicy" variant="secondary" data-testid="agent-auto-restart-policy">
          {{ $t('admin.settings.agents.restart.auto', { policy: autoRestartPolicy }) }}
        </Badge>
      </template>
      <template #headerActions>
        <div class="flex items-center gap-2">
          <AgentRestartAllAction v-if="isAdmin" :disabled="!!error && agents.length === 0" @queued="softResetPage" />
          <Button @click="showAddAgent">
            <Icon name="plus" class="size-4 mr-1" />{{ $t('admin.settings.agents.add') }}
          </Button>
        </div>
      </template>

      <AgentList
        :loading="loading"
        :error="error"
        :agents="agents"
        :is-deleting="isDeleting"
        :is-admin="isAdmin"
        :user-org-id="user.org_id"
        :agent-filters="agentFilters"
        :current-page="page"
        :has-more="hasMore"
        :group-by-host="groupByHost"
        :hosts="hosts"
        @update:current-page="goToPage"
        @update:group-by-host="(value) => (groupByHost = value)"
        @update-filters="(filters) => Object.assign(agentFilters, filters)"
        @edit="editAgent"
        @delete="openDeleteDialog"
        @filters-changed="softResetPage"
        @retry="reload"
      >
        <template #empty-action>
          <Button size="sm" @click="showAddAgent">{{ $t('admin.settings.agents.add') }}</Button>
        </template>
      </AgentList>
    </Settings>

    <!-- Agent Create/Edit Dialog -->
    <AgentDialog
      ref="agentDialogRef"
      v-model:open="dialogOpen"
      :agent="selectedAgent"
      :is-saving="isSaving"
      :save-error="saveError"
      :is-admin="isAdmin"
      :scope-editable="scopeEditable"
      @save="handleSave"
      @cancel="dialogOpen = false"
    />

    <!-- Delete confirmation dialog -->
    <AlertDialog :open="!!agentToDelete" @update:open="(open) => !open && (agentToDelete = undefined)">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('admin.settings.agents.delete_agent') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('admin.settings.agents.delete_confirm') }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" :action="confirmDelete">{{ $t('delete') }}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
</template>

<script lang="ts" setup>
import { cloneDeep } from 'lodash';
import { useLocalStorage } from '@vueuse/core';
import { computed, ref, toRef, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import Settings from '~/components/layout/Settings.vue';
import AgentDialog from '~/components/agent/AgentDialog.vue';
import AgentList from '~/components/agent/AgentList.vue';
import AgentRestartAllAction from '~/components/agent/AgentRestartAllAction.vue';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useAuthentication from '~/compositions/useAuthentication';
import useConfig from '~/compositions/useConfig';
import useNotifications from '~/compositions/useNotifications';
import usePermissions from '~/compositions/usePermissions';
import { usePaginationWithPages } from '~/compositions/usePaginate';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useListQuery } from '~/compositions/useListQuery';
import { announce } from '~/lib/announce';
import type { Agent, AgentHosts, AgentWithToken } from '~/lib/api/types';

const apiClient = useApiClient();
const notifications = useNotifications();
const { user } = useAuthentication();
const { t } = useI18n();

if (!user) {
  throw new Error('Unexpected: User should be authenticated');
}

const { can, canAny } = usePermissions();

// Managing any agent through the global endpoints needs agents:write.
const isAdmin = computed(() => can('agents:write'));
// Creating a global agent needs agents:register; without it the user creates an agent for their own org.
const canRegister = computed(() => can('agents:register'));

// Server-wide active scheduling strategy, surfaced from the injected config.
const schedulingStrategy = useConfig().schedulingStrategy;
// Automatic agent restart policy, shown only when the server restarts agents on its own.
const autoRestartPolicy = computed(() => {
  const policy = useConfig().agentAutoRestart?.policy;
  return policy && policy !== 'off' ? policy : '';
});

// Only someone limited to their own agents needs telling.
const description = computed(() =>
  canAny(['agents:read', 'agents:write']) ? undefined : t('user.settings.agents.desc'),
);

const dialogOpen = ref(false);
const selectedAgent = ref<Agent | null>(null);
// Only the global endpoints take org_ids: creating with agents:register, editing with agents:write.
const scopeEditable = computed(() => canRegister.value && (isAdmin.value || !selectedAgent.value));
const agentToDelete = ref<Agent>();
const agentDialogRef = ref<InstanceType<typeof AgentDialog> | null>(null);

const agentFilters = ref({
  search: '',
  platform: '',
  backend: '',
  sort: 'status',
  order: 'asc',
});

useListQuery('agents', { search: toRef(agentFilters.value, 'search') });

const loadAgents = (page: number) => apiClient.getAgents({ page, ...agentFilters.value });
const { page, goToPage, reload, data: agents, loading, error, hasMore } = usePaginationWithPages(loadAgents);

// Grouped by host, every agent is listed at once, so a host's agents are
// never split across pages.
const groupByHost = useLocalStorage('crow-agents-group-by-host', false);
const hosts = ref<AgentHosts | null>(null);

async function loadHosts() {
  if (!groupByHost.value) {
    hosts.value = null;
    return;
  }
  const { search, platform, backend, sort, order } = agentFilters.value;
  hosts.value = await apiClient.getAgentHosts({ search, platform, backend, sort, order });
}

watch([groupByHost, agentFilters], loadHosts, { deep: true, immediate: true });

// Soft reset for filters - doesn't clear data, just resets to page 1
async function softResetPage() {
  void loadHosts();
  if (page.value !== 1) {
    page.value = 1; // This triggers the watcher to reload without clearing data
  } else {
    await reload();
  }
}

const {
  doSubmit: handleSave,
  isLoading: isSaving,
  error: saveError,
} = useAsyncAction(async (agentData: Partial<Agent>) => {
  const isEditing = !!agentData.id;

  if (isEditing) {
    // Editing: check permissions first
    const canEdit = isAdmin.value || (agentData.org_ids?.includes(user.org_id) ?? false);

    if (!canEdit) {
      throw new Error('Unauthorized: Cannot edit this agent');
    }

    if (isAdmin.value) {
      // Admin uses the global endpoint, which works for any agent regardless of org scope
      await apiClient.updateAgent(agentData as Agent, { silent: true });
    } else {
      // Non-admin: must use the org-scoped endpoint for their own org
      await apiClient.updateOrgAgent(user.org_id, agentData.id!, agentData, { silent: true });
    }

    notifications.notify({ title: t('admin.settings.agents.notify_text_saved'), type: 'success' });

    dialogOpen.value = false;
  } else {
    // Creating: users with agents:register create global agents, others create org-scoped
    let createdAgent: AgentWithToken;
    if (canRegister.value) {
      createdAgent = await apiClient.createAgent(agentData, { silent: true });
    } else {
      createdAgent = await apiClient.createOrgAgent(user.org_id, agentData, { silent: true });
    }

    announce(t('admin.settings.agents.notify_text_created'));

    // Show the created agent with token in dialog
    agentDialogRef.value?.showCreatedAgent(createdAgent);
  }

  softResetPage();
});

function openDeleteDialog(agent: Agent) {
  // Check permissions before showing dialog
  const canDelete = isAdmin.value || (agent.org_ids?.includes(user!.org_id) ?? false);

  if (!canDelete) {
    notifications.notify({
      title: t('notify_title_error'),
      text: 'Unauthorized: Cannot delete this agent',
      type: 'error',
    });
    return;
  }

  agentToDelete.value = agent;
}

const { doSubmit: confirmDelete, isLoading: isDeleting } = useAsyncAction(async () => {
  if (!agentToDelete.value) {
    return;
  }

  const agent = agentToDelete.value;

  if (isAdmin.value) {
    // Admin uses the global endpoint, which works for any agent regardless of org scope
    await apiClient.deleteAgent(agent);
  } else {
    // Non-admin: must use the org-scoped endpoint for their own org
    await apiClient.deleteOrgAgent(user.org_id, agent.id);
  }

  announce(t('admin.settings.agents.notify_text_deleted'));

  agentToDelete.value = undefined;
  softResetPage();
});

function editAgent(agent: Agent) {
  selectedAgent.value = cloneDeep(agent);
  dialogOpen.value = true;
}

function showAddAgent() {
  selectedAgent.value = null;
  dialogOpen.value = true;
}

useCrowTitle(computed(() => [t('admin.settings.agents.agents')]));
</script>
