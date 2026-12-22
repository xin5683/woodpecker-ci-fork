<template>
  <PageState
    :loading="loading"
    :error="error"
    :empty="!registries?.length"
    :error-title="$t('registries.load_failed')"
    @retry="$emit('retry')"
  >
    <template #empty>
      <EmptyState icon="docker" :title="$t('registries.none')"><slot name="empty-action" /></EmptyState>
    </template>
    <div class="divide-y divide-border rounded-md border border-border bg-card">
      <div v-for="registry in registries" :key="registry.id" class="flex items-center gap-3 px-3 py-1.5">
        <span class="font-medium flex-1 min-w-0">{{ registry.address }}</span>
        <Badge v-if="registry.type && registry.type !== 'static'" variant="secondary" class="shrink-0 text-xs">
          {{ registryTypeText(registry.type, $t).label }}
        </Badge>
        <RowActions
          class="shrink-0"
          :name="registry.address"
          :loading="isDeleting"
          :actions="[
            {
              label: registry.readonly ? $t('registries.view') : $t('registries.edit'),
              icon: registry.readonly ? 'chevron-right' : 'edit',
              onSelect: () => editRegistry(registry),
            },
            ...(registry.readonly
              ? []
              : [
                  {
                    label: $t('registries.delete'),
                    icon: 'trash' as const,
                    destructive: true,
                    disabled: isDeleting,
                    onSelect: () => (registryToDelete = registry),
                  },
                ]),
          ]"
        />
      </div>
    </div>
    <AlertDialog :open="!!registryToDelete" @update:open="(open) => !open && (registryToDelete = undefined)">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('registries.delete') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('registries.delete_confirm', { name: registryToDelete?.address ?? '' }) }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            :loading="isDeleting"
            @click="registryToDelete && deleteRegistry(registryToDelete)"
          >
            {{ $t('delete') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </PageState>
</template>

<script lang="ts" setup>
import { ref, toRef } from 'vue';

import EmptyState from '~/components/layout/EmptyState.vue';
import PageState from '~/components/layout/PageState.vue';
import RowActions from '~/components/layout/RowActions.vue';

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
import { Badge } from '~/components/ui/badge';
import type { Registry } from '~/lib/api/types';
import { registryTypeText } from '~/lib/registry-form';

const props = defineProps<{
  loading?: boolean;
  error?: unknown;
  modelValue: (Registry & { edit?: boolean })[];
  isDeleting: boolean;
}>();

const emit = defineEmits<{
  (event: 'retry'): void;
  (event: 'edit', registry: Registry): void;
  (event: 'delete', registry: Registry): void;
}>();

const registries = toRef(props, 'modelValue');

const registryToDelete = ref<Registry>();

function editRegistry(registry: Registry) {
  emit('edit', registry);
}

function deleteRegistry(registry: Registry) {
  emit('delete', registry);
}
</script>
