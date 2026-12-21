<template>
  <Settings :title="$t('secrets.secrets')" :description="$t('org.settings.secrets.desc')" docs-url="usage/secrets">
    <template #headerActions>
      <SecretDialog
        v-model:open="isDialogOpen"
        :secret="selectedSecret"
        :is-saving="isSaving"
        :save-error="saveError"
        lock-scope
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
    </template>
    <SecretListGrouped
      :loading="loading"
      :error="error"
      context="org"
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
  </Settings>
</template>

<script lang="ts" setup>
import { cloneDeep } from 'lodash';
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import Settings from '~/components/layout/Settings.vue';
import SecretDialog from '~/components/secrets/SecretDialog.vue';
import SecretListGrouped from '~/components/secrets/SecretListGrouped.vue';
import { Button } from '~/components/ui/button';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { requiredInject } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import { usePagination } from '~/compositions/usePaginate';
import { announce } from '~/lib/announce';
import { toScopedSecrets } from '~/lib/secret-scope';
import { WebhookEvents } from '~/lib/api/types';
import type { Secret, SecretWithOrg } from '~/lib/api/types';

const apiClient = useApiClient();
const notifications = useNotifications();
const i18n = useI18n();

const org = requiredInject('org');
const searchTerm = ref('');
const isDialogOpen = ref(false);
const selectedSecret = ref<Partial<SecretWithOrg>>();

const emptySecret = computed<Partial<SecretWithOrg>>(() => ({
  name: '',
  value: '',
  images: [],
  events: [WebhookEvents.Push],
  scope_type: 'org',
  org_id: org.value.id,
  source: 'internal',
}));

async function loadSecrets(page: number): Promise<Secret[] | null> {
  return apiClient.getOrgSecretList(org.value.id, { page });
}

const { resetPage, data: _secrets, loading, error } = usePagination(loadSecrets, () => !isDialogOpen.value);

const secrets = computed(() => toScopedSecrets(_secrets.value, { orgName: org.value.name }));

const {
  doSubmit: createSecret,
  isLoading: isSaving,
  error: saveError,
} = useAsyncAction(async (secret: Partial<Secret>) => {
  if (secret.id) {
    await apiClient.updateOrgSecret(org.value.id, secret, { silent: true });
  } else {
    await apiClient.createOrgSecret(org.value.id, secret, { silent: true });
  }
  if (secret.id) {
    notifications.notify({ title: i18n.t('secrets.notify_text_saved'), type: 'success' });
  } else {
    announce(i18n.t('secrets.notify_text_created'));
  }
  handleDialogClose();
  await resetPage();
});

const { doSubmit: deleteSecret, isLoading: isDeleting } = useAsyncAction(async (secret: SecretWithOrg) => {
  await apiClient.deleteOrgSecret(org.value.id, secret.name);
  announce(i18n.t('secrets.notify_text_deleted'));
  await resetPage();
});

const { doSubmit: bulkDeleteSecrets, isLoading: isBulkDeleting } = useAsyncAction(async (secrets: SecretWithOrg[]) => {
  for (const secret of secrets) {
    await apiClient.deleteOrgSecret(org.value.id, secret.name);
  }
  notifications.notify({ title: i18n.t('secrets.notify_text_deleted'), type: 'success' });
  await resetPage();
});

function editSecret(secret: SecretWithOrg) {
  selectedSecret.value = cloneDeep(secret);
  isDialogOpen.value = true;
}

function showAddSecret() {
  selectedSecret.value = cloneDeep(emptySecret.value);
  isDialogOpen.value = true;
}

function handleDialogClose() {
  selectedSecret.value = undefined;
  isDialogOpen.value = false;
}

useCrowTitle(computed(() => [i18n.t('secrets.secrets'), org.value.name]));
</script>
