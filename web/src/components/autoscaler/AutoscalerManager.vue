<template>
  <Settings :title="$t('admin.settings.autoscalers.autoscalers')" :description>
    <template #headerActions>
      <Button v-if="selectedAutoscaler" @click="selectedAutoscaler = undefined">
        <Icon name="back" class="size-4 mr-1" />{{ $t('admin.settings.autoscalers.show') }}
      </Button>
      <Button v-else-if="canCreate" @click="showAddAutoscaler">
        <Icon name="plus" class="size-4 mr-1" />{{ $t('admin.settings.autoscalers.add') }}
      </Button>
    </template>
    <template #headerEnd>
      <slot name="headerEnd" />
    </template>

    <!-- Show token after creation -->
    <Panel v-if="createdAutoscalerToken" class="mb-6 !border-status-warning/40 !bg-tint-warning">
      <div class="flex items-start gap-3">
        <Icon name="alert" class="h-5 w-5 text-status-warning shrink-0 mt-0.5" />
        <div class="flex-1 min-w-0">
          <h3 class="text-sm font-semibold text-status-warning mb-2">
            {{ $t('admin.settings.autoscalers.token_warning') }}
          </h3>
          <div class="flex items-center gap-2">
            <code
              class="flex-1 px-3 py-2 bg-card border border-status-warning/40 rounded text-xs font-mono overflow-x-auto"
            >
              {{ createdAutoscalerToken }}
            </code>
            <IconButton
              :icon="isCopied() ? 'ph:check' : 'content-copy'"
              :title="isCopied() ? $t('copied') : $t('admin.settings.autoscalers.token_copy')"
              @click="copy(createdAutoscalerToken!)"
            />
          </div>
        </div>
        <IconButton icon="close" class="shrink-0" @click="createdAutoscalerToken = undefined" />
      </div>
    </Panel>

    <AutoscalerList
      v-if="!selectedAutoscaler"
      :loading="loading"
      :error="error"
      :autoscalers="autoscalers"
      :is-deleting="isDeleting"
      :autoscaler-filters="autoscalerFilters"
      :current-page="page"
      :has-more="hasMore"
      :is-jumping-to-last="isJumpingToLast"
      :can-write="canWrite"
      @update:current-page="goToPage"
      @jump-to-last="handleJumpToLast"
      @update-filters="(filters) => emit('updateFilters', filters)"
      @toggle-enabled="toggleEnabled"
      @delete="openDeleteDialog"
      @filters-changed="resetPage"
      @retry="reload"
    />
    <AutoscalerForm
      v-else
      v-model="selectedAutoscaler"
      :is-saving="isSaving"
      @save="saveAutoscaler"
      @cancel="selectedAutoscaler = undefined"
    />
  </Settings>

  <!-- Delete confirmation dialog -->
  <AlertDialog :open="!!autoscalerToDelete" @update:open="(open) => !open && (autoscalerToDelete = undefined)">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>{{ $t('admin.settings.autoscalers.delete_autoscaler') }}</AlertDialogTitle>
        <AlertDialogDescription>
          {{ $t('admin.settings.autoscalers.delete_confirm') }}
        </AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
        <AlertDialogAction variant="destructive" :action="confirmDelete">{{ $t('delete') }}</AlertDialogAction>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import IconButton from '~/components/atomic/IconButton.vue';
import Panel from '~/components/layout/Panel.vue';
import Settings from '~/components/layout/Settings.vue';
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
import { useActionFeedback } from '~/compositions/useActionFeedback';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { usePaginationWithPages } from '~/compositions/usePaginate';
import { announce } from '~/lib/announce';
import type { Autoscaler, AutoscalerWithToken } from '~/lib/api/types';

import AutoscalerForm from './AutoscalerForm.vue';
import AutoscalerList from './AutoscalerList.vue';

const props = withDefaults(
  defineProps<{
    description: string;
    // Whether the user may enable, disable and delete autoscalers (agents:write).
    canWrite?: boolean;
    // Whether the user may create autoscalers, which mints a token (agents:register).
    canCreate?: boolean;
    loadAutoscalers: (page: number) => Promise<Autoscaler[] | null>;
    createAutoscaler: (autoscaler: Partial<Autoscaler>) => Promise<AutoscalerWithToken>;
    updateAutoscaler: (autoscaler: Autoscaler) => Promise<Autoscaler | void>;
    deleteAutoscaler: (autoscaler: Autoscaler) => Promise<unknown>;
    autoscalerFilters: {
      search: string;
      enabled?: string;
      sort: string;
      order: string;
    };
  }>(),
  { canWrite: true, canCreate: true },
);

const emit = defineEmits<{
  updateFilters: [filters: { search?: string; enabled?: string; sort?: string; order?: string }];
}>();

const { t } = useI18n();

const selectedAutoscaler = ref<Partial<Autoscaler>>();
const createdAutoscalerToken = ref<string>();
const { isActive: isCopied, copy } = useActionFeedback();
const autoscalerToDelete = ref<Autoscaler>();

const {
  page,
  resetPage,
  goToPage,
  goToLastPage,
  reload,
  data: autoscalers,
  loading,
  error,
  hasMore,
} = usePaginationWithPages(props.loadAutoscalers);

const isJumpingToLast = ref(false);

async function handleJumpToLast() {
  isJumpingToLast.value = true;
  try {
    await goToLastPage();
  } finally {
    isJumpingToLast.value = false;
  }
}

const { doSubmit: saveAutoscaler, isLoading: isSaving } = useAsyncAction(async () => {
  if (!selectedAutoscaler.value) {
    throw new Error("Unexpected: Can't get autoscaler");
  }

  const result = await props.createAutoscaler(selectedAutoscaler.value);
  createdAutoscalerToken.value = result.token;
  selectedAutoscaler.value = undefined;
  announce(t('admin.settings.autoscalers.notify_text_created'));
  await resetPage();
});

const { doSubmit: toggleEnabled } = useAsyncAction(async (_autoscaler: Autoscaler) => {
  const updatedAutoscaler = { ..._autoscaler, enabled: !_autoscaler.enabled };
  await props.updateAutoscaler(updatedAutoscaler);
  announce(
    updatedAutoscaler.enabled
      ? t('admin.settings.autoscalers.notify_text_enabled')
      : t('admin.settings.autoscalers.notify_text_disabled'),
  );
  await resetPage();
});

function openDeleteDialog(autoscaler: Autoscaler) {
  autoscalerToDelete.value = autoscaler;
}

const { doSubmit: confirmDelete, isLoading: isDeleting } = useAsyncAction(async () => {
  if (!autoscalerToDelete.value) {
    return;
  }

  await props.deleteAutoscaler(autoscalerToDelete.value);
  announce(t('admin.settings.autoscalers.notify_text_deleted'));
  autoscalerToDelete.value = undefined;
  await resetPage();
});

function showAddAutoscaler() {
  selectedAutoscaler.value = { name: '' };
}
</script>
