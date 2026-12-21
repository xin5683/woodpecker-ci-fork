<template>
  <Scaffold :description="$t('secrets.all_secrets_desc')">
    <template #title>
      {{ $t('secrets.all_secrets') }}
    </template>

    <template #headerActions>
      <div class="flex items-center gap-3 flex-wrap">
        <SecretDialog
          v-model:open="isDialogOpen"
          :secret="selectedSecret"
          :is-saving="isSaving"
          :save-error="saveError"
          @save="createSecret"
          @cancel="handleDialogClose"
        >
          <template #trigger>
            <Button size="sm" @click="showAddSecret">
              <Icon name="plus" class="mr-2 h-4 w-4" />
              {{ $t('secrets.add') }}
            </Button>
          </template>
        </SecretDialog>
      </div>
    </template>

    <div class="space-y-4">
      <SecretListGrouped
        :loading="loading"
        :error="error"
        :secrets="secrets"
        :is-deleting="isDeleting || isBulkDeleting"
        :search-term="searchTerm"
        @edit="editSecret"
        @delete="deleteSecret"
        @bulk-delete="bulkDeleteSecrets"
        @update:search-term="searchTerm = $event"
        @retry="resetPage"
      >
        <template #empty-action>
          <Button size="sm" @click="showAddSecret">{{ $t('secrets.add') }}</Button>
        </template>
      </SecretListGrouped>
    </div>
  </Scaffold>
</template>

<script lang="ts" setup>
import { useListQuery } from '~/compositions/useListQuery';
import { cloneDeep } from 'lodash';
import { watchDebounced } from '@vueuse/core';
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import SecretDialog from '~/components/secrets/SecretDialog.vue';
import SecretListGrouped from '~/components/secrets/SecretListGrouped.vue';
import { Button } from '~/components/ui/button';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useAuthentication from '~/compositions/useAuthentication';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import useNotifications from '~/compositions/useNotifications';
import { usePagination } from '~/compositions/usePaginate';
import { announce } from '~/lib/announce';
import { WebhookEvents } from '~/lib/api/types';
import type { SecretWithOrg } from '~/lib/api/types';

const emptySecret: Partial<SecretWithOrg> = {
  name: '',
  value: '',
  images: [],
  events: [WebhookEvents.Push],
  scope_type: 'user',
  source: 'internal',
};

const apiClient = useApiClient();
const notifications = useNotifications();
const { t } = useI18n();
const { user } = useAuthentication();

const searchTerm = ref('');
useListQuery('user-secrets', { search: searchTerm });
const isDialogOpen = ref(false);
const selectedSecret = ref<Partial<SecretWithOrg>>();

async function loadSecrets(page: number) {
  return apiClient.getUserSecretList({
    scope: 'user,org,global,repo',
    search: searchTerm.value,
    page,
  });
}

const { resetPage, data: secrets, loading, error } = usePagination(loadSecrets, () => true);

// Reload when search changes
watchDebounced(
  searchTerm,
  async () => {
    await resetPage();
  },
  { debounce: 300 },
);

const {
  doSubmit: createSecret,
  isLoading: isSaving,
  error: saveError,
} = useAsyncAction(async (secretData: Partial<SecretWithOrg>) => {
  if (!secretData || !user) {
    throw new Error("Unexpected: Can't get secret or user");
  }

  // Use the passed secretData instead of selectedSecret.value
  const secret = secretData;
  const isEditing = !!secret.id;

  // Determine target org based on scope
  let targetOrgId = user.org_id;
  if (secret.scope_type === 'global') {
    // Use global endpoint
    if (isEditing) {
      await apiClient.updateGlobalSecret(secret, { silent: true });
    } else {
      await apiClient.createGlobalSecret(secret, { silent: true });
    }
  } else if (secret.scope_type === 'repo') {
    // Repo secrets
    if (!secret.repo_id) {
      throw new Error('Repo ID not found for repo secret');
    }
    if (isEditing) {
      await apiClient.updateSecret(secret.repo_id, secret, { silent: true });
    } else {
      await apiClient.createSecret(secret.repo_id, secret, { silent: true });
    }
  } else if (secret.scope_type === 'org' && secret.org_id) {
    targetOrgId = secret.org_id;
    if (isEditing) {
      await apiClient.updateOrgSecret(targetOrgId, secret, { silent: true });
    } else {
      await apiClient.createOrgSecret(targetOrgId, secret, { silent: true });
    }
  } else {
    // User/personal org
    if (isEditing) {
      await apiClient.updateOrgSecret(targetOrgId, secret, { silent: true });
    } else {
      await apiClient.createOrgSecret(targetOrgId, secret, { silent: true });
    }
  }

  if (isEditing) {
    notifications.notify({ title: t('secrets.notify_text_saved'), type: 'success' });
  } else {
    announce(t('secrets.notify_text_created'));
  }

  isDialogOpen.value = false;
  selectedSecret.value = undefined;
  await resetPage();
});

async function deleteOneSecret(secret: SecretWithOrg) {
  if (!user) {
    throw new Error('Unexpected: User not found');
  }

  if (secret.scope_type === 'global') {
    await apiClient.deleteGlobalSecret(secret.name);
  } else if (secret.scope_type === 'repo') {
    if (!secret.repo_id) {
      throw new Error('Repo ID not found for repo secret');
    }
    await apiClient.deleteSecret(secret.repo_id, secret.name);
  } else {
    // org or user scope
    const targetOrgId = secret.org_id || user.org_id;
    await apiClient.deleteOrgSecret(targetOrgId, secret.name);
  }
}

const { doSubmit: deleteSecret, isLoading: isDeleting } = useAsyncAction(async (secret: SecretWithOrg) => {
  await deleteOneSecret(secret);

  announce(t('secrets.notify_text_deleted'));

  await resetPage();
});

const { doSubmit: bulkDeleteSecrets, isLoading: isBulkDeleting } = useAsyncAction(async (secrets: SecretWithOrg[]) => {
  for (const secret of secrets) {
    await deleteOneSecret(secret);
  }

  notifications.notify({ title: t('secrets.notify_text_deleted'), type: 'success' });

  await resetPage();
});

function editSecret(secret: SecretWithOrg) {
  selectedSecret.value = cloneDeep(secret);
  isDialogOpen.value = true;
}

function showAddSecret() {
  selectedSecret.value = cloneDeep(emptySecret);
  isDialogOpen.value = true;
}

function handleDialogClose() {
  selectedSecret.value = undefined;
  isDialogOpen.value = false;
}

useCrowTitle(computed(() => [t('secrets.all_secrets')]));
</script>
