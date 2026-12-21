<template>
  <Settings
    :title="$t('registries.registries')"
    :description="$t('admin.settings.registries.desc')"
    docs-url="usage/registries"
  >
    <template #headerActions>
      <Button v-if="selectedRegistry" @click="selectedRegistry = undefined">
        <Icon name="back" class="size-4 mr-1" />{{ $t('registries.show') }}
      </Button>
      <Button v-else @click="showAddRegistry">
        <Icon name="plus" class="size-4 mr-1" />{{ $t('registries.add') }}
      </Button>
    </template>
    <template #headerEnd> <Warning class="mt-4 text-sm" :text="$t('admin.settings.registries.warning')" /> </template>
    <RegistryList
      v-if="!selectedRegistry"
      v-model="registries"
      :loading="loading"
      :error="error"
      :is-deleting="isDeleting"
      @edit="editRegistry"
      @delete="deleteRegistry"
      @retry="resetPage"
    >
      <template #empty-action>
        <Button size="sm" @click="showAddRegistry">{{ $t('registries.add') }}</Button>
      </template>
    </RegistryList>
    <RegistryEdit
      v-else
      v-model="selectedRegistry"
      :is-saving="isSaving"
      :save-error="saveError"
      @save="createRegistry"
      @cancel="selectedRegistry = undefined"
    />
  </Settings>
</template>

<script lang="ts" setup>
import { cloneDeep } from 'lodash';
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import Warning from '~/components/atomic/Warning.vue';
import { Button } from '~/components/ui/button';
import Settings from '~/components/layout/Settings.vue';
import RegistryEdit from '~/components/registry/RegistryEdit.vue';
import RegistryList from '~/components/registry/RegistryList.vue';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useNotifications from '~/compositions/useNotifications';
import { usePagination } from '~/compositions/usePaginate';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { announce } from '~/lib/announce';
import type { Registry } from '~/lib/api/types';

const emptyRegistry: Partial<Registry> = {
  address: '',
  username: '',
  password: '',
};

const apiClient = useApiClient();
const notifications = useNotifications();
const i18n = useI18n();

const selectedRegistry = ref<Partial<Registry>>();
const isEditingRegistry = computed(() => !!selectedRegistry.value?.id);

async function loadRegistries(page: number): Promise<Registry[] | null> {
  return apiClient.getGlobalRegistryList({ page });
}

const { resetPage, data: registries, loading, error } = usePagination(loadRegistries, () => !selectedRegistry.value);

const {
  doSubmit: createRegistry,
  isLoading: isSaving,
  error: saveError,
} = useAsyncAction(async () => {
  if (!selectedRegistry.value) {
    throw new Error("Unexpected: Can't get registry");
  }

  if (isEditingRegistry.value) {
    await apiClient.updateGlobalRegistry(selectedRegistry.value, { silent: true });
  } else {
    await apiClient.createGlobalRegistry(selectedRegistry.value, { silent: true });
  }
  if (isEditingRegistry.value) {
    notifications.notify({ title: i18n.t('registries.notify_text_saved'), type: 'success' });
  } else {
    announce(i18n.t('registries.notify_text_created'));
  }
  selectedRegistry.value = undefined;
  await resetPage();
});

const { doSubmit: deleteRegistry, isLoading: isDeleting } = useAsyncAction(async (_registry: Registry) => {
  await apiClient.deleteGlobalRegistry(_registry.address);
  announce(i18n.t('registries.notify_text_deleted'));
  await resetPage();
});

function editRegistry(registry: Registry) {
  selectedRegistry.value = cloneDeep(registry);
}

function showAddRegistry() {
  selectedRegistry.value = cloneDeep(emptyRegistry);
}

useCrowTitle(computed(() => [i18n.t('registries.registries'), i18n.t('admin.settings.settings')]));
</script>
