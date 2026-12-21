<template>
  <AgentDialog
    ref="dialogRef"
    v-model:open="isOpen"
    :agent="null"
    :is-saving="isSaving"
    :save-error="saveError"
    :is-admin="isAdmin"
    @save="handleSave"
    @cancel="handleCancel"
  />
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import AgentDialog from '~/components/agent/AgentDialog.vue';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useAuthentication from '~/compositions/useAuthentication';
import { useGlobalDialogs } from '~/compositions/useGlobalDialogs';
import { announce } from '~/lib/announce';
import type { Agent } from '~/lib/api/types';

const { t } = useI18n();
const apiClient = useApiClient();
const { agentDialog } = useGlobalDialogs();
const { user } = useAuthentication();

const isAdmin = computed(() => !!user?.admin);
const dialogRef = ref<InstanceType<typeof AgentDialog> | null>(null);

const isOpen = computed({
  get: () => agentDialog.isOpen.value,
  set: (value) => {
    if (!value) {
      agentDialog.close();
    }
  },
});

const {
  doSubmit: handleSave,
  isLoading: isSaving,
  error: saveError,
} = useAsyncAction(async (agentData: Partial<Agent>) => {
  const createdAgent = await apiClient.createAgent(agentData, { silent: true });

  announce(t('admin.settings.agents.notify_text_created'));

  // Show the created agent with token
  dialogRef.value?.showCreatedAgent(createdAgent);
});

function handleCancel() {
  agentDialog.close();
}
</script>
