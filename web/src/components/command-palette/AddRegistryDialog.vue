<template>
  <Dialog v-model:open="isOpen">
    <FormDialogContent>
      <DialogHeader>
        <DialogTitle>{{ $t('registries.add') }}</DialogTitle>
        <DialogDescription>
          {{ $t('registries.add_desc') }}
        </DialogDescription>
      </DialogHeader>

      <RegistryEdit
        v-model="selectedRegistry"
        :is-saving="isSaving"
        :save-error="saveError"
        @save="handleSave"
        @cancel="requestClose"
      />
    </FormDialogContent>
    <DiscardChangesDialog v-model:open="confirmOpen" @discard="discard" />
  </Dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import FormDialogContent from '~/components/form/FormDialogContent.vue';
import DiscardChangesDialog from '~/components/layout/DiscardChangesDialog.vue';
import RegistryEdit from '~/components/registry/RegistryEdit.vue';
import { Dialog, DialogDescription, DialogHeader, DialogTitle } from '~/components/ui/dialog';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useDirtyGuard } from '~/compositions/useDirtyGuard';
import { useGlobalDialogs } from '~/compositions/useGlobalDialogs';
import useNotifications from '~/compositions/useNotifications';
import type { Registry } from '~/lib/api/types';

const { t } = useI18n();
const apiClient = useApiClient();
const notifications = useNotifications();
const { registryDialog } = useGlobalDialogs();

function emptyRegistry(): Partial<Registry> {
  return { address: '', username: '', password: '' };
}

const selectedRegistry = ref<Partial<Registry>>(emptyRegistry());

function handleCancel() {
  selectedRegistry.value = emptyRegistry();
  registryDialog.close();
}

const { confirmOpen, requestClose, discard } = useDirtyGuard(
  () => Object.values(selectedRegistry.value).some(Boolean),
  handleCancel,
);

const isOpen = computed({
  get: () => registryDialog.isOpen.value,
  set: (open) => {
    if (open) {
      registryDialog.isOpen.value = true;
    } else {
      requestClose();
    }
  },
});

watch(registryDialog.isOpen, () => {
  confirmOpen.value = false;
});

const {
  doSubmit: handleSave,
  isLoading: isSaving,
  error: saveError,
} = useAsyncAction(async () => {
  if (!selectedRegistry.value) {
    throw new Error("Unexpected: Can't get registry");
  }

  await apiClient.createGlobalRegistry(selectedRegistry.value, { silent: true });

  notifications.notify({ title: t('registries.notify_text_created'), type: 'success' });

  selectedRegistry.value = emptyRegistry();
  registryDialog.close();
});
</script>
