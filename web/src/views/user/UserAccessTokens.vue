<template>
  <Scaffold :description="$t('access_tokens.desc')">
    <template #title>
      {{ $t('access_tokens.title') }}
    </template>

    <template #headerActions>
      <div class="flex items-center gap-3 flex-wrap">
        <AccessTokenDialog
          v-model:open="isDialogOpen"
          :created-token="createdToken"
          :is-saving="isSaving"
          :save-error="createError"
          @save="createToken"
          @cancel="handleDialogClose"
        >
          <template #trigger>
            <Button size="sm">
              <Icon name="plus" class="mr-2 h-4 w-4" />
              {{ $t('access_tokens.create') }}
            </Button>
          </template>
        </AccessTokenDialog>
      </div>
    </template>

    <div class="space-y-6">
      <!-- Info Alert -->
      <Alert>
        <Icon name="ph:info" class="h-4 w-4" />
        <AlertDescription>
          {{ $t('access_tokens.info') }}
        </AlertDescription>
      </Alert>

      <!-- Token Table -->
      <AccessTokenTable
        :loading="loading"
        :error="error"
        :tokens="tokens"
        :is-deleting="isDeleting || isBulkDeleting"
        :is-updating="isUpdating"
        @delete="deleteToken"
        @bulk-delete="bulkDeleteTokens"
        @update="updateToken"
        @retry="resetPage"
      >
        <template #empty-action>
          <Button size="sm" @click="isDialogOpen = true">{{ $t('access_tokens.create') }}</Button>
        </template>
      </AccessTokenTable>
    </div>
  </Scaffold>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import AccessTokenDialog from '~/components/access-tokens/AccessTokenDialog.vue';
import AccessTokenTable from '~/components/access-tokens/AccessTokenTable.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import { Alert, AlertDescription } from '~/components/ui/alert';
import { Button } from '~/components/ui/button';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import useNotifications from '~/compositions/useNotifications';
import { usePagination } from '~/compositions/usePaginate';
import { announce } from '~/lib/announce';
import type { AccessTokenWithSecret, CreateAccessTokenRequest, UpdateAccessTokenRequest } from '~/lib/api/types';

const apiClient = useApiClient();
const notifications = useNotifications();
const { t } = useI18n();

const isDialogOpen = ref(false);
const createdToken = ref<AccessTokenWithSecret | null>(null);

async function loadTokens(page: number) {
  return apiClient.getAccessTokenList({ page });
}

const { resetPage, data: tokens, loading, error } = usePagination(loadTokens, () => true);

const {
  doSubmit: createToken,
  isLoading: isSaving,
  error: createError,
} = useAsyncAction(async (data: CreateAccessTokenRequest) => {
  const result = await apiClient.createAccessToken(data, { silent: true });
  createdToken.value = result;

  announce(t('access_tokens.notify_created'));

  await resetPage();
});

const { doSubmit: deleteToken, isLoading: isDeleting } = useAsyncAction(async (tokenId: number) => {
  await apiClient.deleteAccessToken(tokenId);

  announce(t('access_tokens.notify_deleted'));

  await resetPage();
});

const { doSubmit: bulkDeleteTokens, isLoading: isBulkDeleting } = useAsyncAction(async (tokenIds: number[]) => {
  await apiClient.deleteAccessTokenBatch(tokenIds);

  notifications.notify({ title: t('access_tokens.notify_bulk_deleted', { count: tokenIds.length }), type: 'success' });

  await resetPage();
});

const { doSubmit: updateToken, isLoading: isUpdating } = useAsyncAction(
  async (tokenId: number, data: UpdateAccessTokenRequest) => {
    await apiClient.updateAccessToken(tokenId, data);

    notifications.notify({ title: t('access_tokens.notify_updated'), type: 'success' });

    await resetPage();
  },
);

function handleDialogClose() {
  createdToken.value = null;
  isDialogOpen.value = false;
}

useCrowTitle(computed(() => [t('access_tokens.title')]));
</script>
