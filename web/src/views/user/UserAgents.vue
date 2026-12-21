<template>
  <div class="flex min-h-0 min-w-0 flex-1 flex-col">
    <Settings :title="$t('admin.settings.agents.agents')" :description="$t('user.settings.agents.desc')">
      <template #headerActions>
        <Button v-if="selectedAgent" @click="selectedAgent = undefined">
          <Icon name="back" class="size-4 mr-1" />{{ $t('admin.settings.agents.show') }}
        </Button>
        <Button v-else @click="showAddAgent">
          <Icon name="plus" class="size-4 mr-1" />{{ $t('admin.settings.agents.add') }}
        </Button>
      </template>

      <AgentList
        v-if="!selectedAgent"
        :loading="loading"
        :error="error"
        :agents="agents"
        :is-deleting="isDeleting"
        :user-org-id="user.org_id"
        :agent-filters="agentFilters"
        :current-page="page"
        :has-more="hasMore"
        @update:current-page="goToPage"
        @update-filters="(filters) => Object.assign(agentFilters, filters)"
        @edit="editAgent"
        @delete="agentToDelete = $event"
        @filters-changed="resetPage"
        @retry="reload"
      >
        <template #empty-action>
          <Button size="sm" @click="showAddAgent">{{ $t('admin.settings.agents.add') }}</Button>
        </template>
      </AgentList>
      <AgentForm
        v-else
        v-model="selectedAgent"
        :is-editing-agent="isEditingAgent"
        :is-saving="isSaving"
        :save-error="saveError"
        @save="saveAgent"
        @cancel="selectedAgent = undefined"
      />

      <AlertDialog :open="!!agentToDelete" @update:open="(open) => !open && (agentToDelete = undefined)">
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{{ $t('admin.settings.agents.delete_agent') }}</AlertDialogTitle>
            <AlertDialogDescription>{{ $t('admin.settings.agents.delete_confirm') }}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
            <AlertDialogAction variant="destructive" :action="deleteAgent">{{ $t('delete') }}</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Settings>
  </div>
</template>

<script lang="ts" setup>
import { cloneDeep } from 'lodash';
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import Settings from '~/components/layout/Settings.vue';
import AgentForm from '~/components/agent/AgentForm.vue';
import AgentList from '~/components/agent/AgentList.vue';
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
import useNotifications from '~/compositions/useNotifications';
import { usePaginationWithPages } from '~/compositions/usePaginate';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { announce } from '~/lib/announce';
import type { Agent, AgentWithToken } from '~/lib/api/types';

const apiClient = useApiClient();
const notifications = useNotifications();
const { user } = useAuthentication();
const { t } = useI18n();

if (!user) {
  throw new Error('Unexpected: User should be authenticated');
}

const selectedAgent = ref<Partial<AgentWithToken>>();
const isEditingAgent = computed(() => !!selectedAgent.value?.id);

// Agent list filters
const agentFilters = ref({
  search: '',
  platform: '',
  backend: '',
  sort: 'status',
  order: 'asc',
});

const loadAgents = (page: number) => apiClient.getAgents({ page, ...agentFilters.value });
const { page, resetPage, reload, goToPage, data: agents, loading, error, hasMore } = usePaginationWithPages(loadAgents);

const {
  doSubmit: saveAgent,
  isLoading: isSaving,
  error: saveError,
} = useAsyncAction(async () => {
  if (!selectedAgent.value) {
    throw new Error("Unexpected: Can't get agent");
  }

  if (isEditingAgent.value) {
    await apiClient.updateOrgAgent(user.org_id, selectedAgent.value.id!, selectedAgent.value, { silent: true });
    selectedAgent.value = undefined;
    notifications.notify({ title: t('admin.settings.agents.notify_text_saved'), type: 'success' });
  } else {
    selectedAgent.value = await apiClient.createOrgAgent(user.org_id, selectedAgent.value, { silent: true });
    announce(t('admin.settings.agents.notify_text_created'));
  }
  await resetPage();
});

const agentToDelete = ref<Agent>();

const { doSubmit: deleteAgent, isLoading: isDeleting } = useAsyncAction(async () => {
  if (!agentToDelete.value) {
    return;
  }

  await apiClient.deleteOrgAgent(user.org_id, agentToDelete.value.id);
  agentToDelete.value = undefined;
  announce(t('admin.settings.agents.notify_text_deleted'));
  await resetPage();
});

function editAgent(agent: Agent) {
  saveError.value = undefined;
  selectedAgent.value = cloneDeep(agent);
}

function showAddAgent() {
  saveError.value = undefined;
  selectedAgent.value = { name: '' };
}

useCrowTitle(computed(() => [t('admin.settings.agents.agents'), t('user.settings.settings')]));
</script>
