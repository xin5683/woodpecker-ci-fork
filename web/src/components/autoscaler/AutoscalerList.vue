<template>
  <!-- Filter controls -->
  <div class="mb-4">
    <ListToolbar
      v-model:search="searchQuery"
      :disabled="!!props.error && displayedAutoscalers.length === 0"
      :search-placeholder="$t('admin.settings.autoscalers.search')"
    >
      <template #view>
        <!-- The table sorts from its headers. A phone shows cards, which have none. -->
        <SortMenu
          class="md:hidden"
          :model-value="sortBy"
          :options="sortOptions"
          :descending="sortReverse"
          @update:model-value="updateSort"
          @update:descending="updateSortOrder"
        />
      </template>
    </ListToolbar>
  </div>

  <!-- Autoscaler Cards Grid -->
  <PageState
    :loading="props.loading"
    :error="props.error"
    :empty="displayedAutoscalers.length === 0"
    :error-title="$t('admin.settings.autoscalers.load_failed')"
    @retry="$emit('retry')"
  >
    <template #empty>
      <ZeroResults v-if="hasActiveFilters" @clear="clearFilters" />
      <EmptyState v-else icon="autoscaler" :title="$t('admin.settings.autoscalers.none')">
        <Button as-child variant="outline" size="sm">
          <a href="https://docs.crowci.com/dev/configuration/autoscaler/" target="_blank" rel="noopener noreferrer">
            {{ $t('admin.settings.autoscalers.none_learn_more') }}
          </a>
        </Button>
      </EmptyState>
    </template>

    <div class="space-y-3">
      <AutoscalerTable
        :autoscalers="displayedAutoscalers"
        :can-write="props.canWrite"
        :is-deleting="props.isDeleting"
        :sort="sortBy"
        :sort-descending="sortReverse"
        @toggle-enabled="$emit('toggleEnabled', $event)"
        @delete="$emit('delete', $event)"
        @sort="toggleSort"
      />

      <!-- Pagination -->
      <Pagination
        v-if="displayedAutoscalers.length > 0"
        :current-page="props.currentPage"
        :total-pages="totalPages"
        :has-more="props.hasMore"
        :is-jumping-to-last="props.isJumpingToLast"
        @update:current-page="$emit('update:current-page', $event)"
        @jump-to-last="$emit('jumpToLast')"
      />
    </div>
  </PageState>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { watchDebounced } from '@vueuse/core';

import Pagination from '~/components/atomic/Pagination.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import ZeroResults from '~/components/layout/ZeroResults.vue';
import SortMenu from '~/components/layout/SortMenu.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import AutoscalerTable from '~/components/autoscaler/AutoscalerTable.vue';
import PageState from '~/components/layout/PageState.vue';
import { Button } from '~/components/ui/button';

import type { Autoscaler } from '~/lib/api/types';
import type { SelectOption } from '~/components/form/form.types';

const props = withDefaults(
  defineProps<{
    autoscalers: Autoscaler[];
    // Whether the enable, disable and delete actions are shown.
    canWrite?: boolean;
    isDeleting: boolean;
    loading: boolean;
    error?: unknown;
    autoscalerFilters: {
      search: string;
      enabled?: string;
      sort: string;
      order: string;
    };
    currentPage: number;
    hasMore?: boolean;
    isJumpingToLast?: boolean;
  }>(),
  { canWrite: true, hasMore: false, isJumpingToLast: false },
);

const emit = defineEmits<{
  toggleEnabled: [autoscaler: Autoscaler];
  delete: [autoscaler: Autoscaler];
  retry: [];
  filtersChanged: [];
  'update:current-page': [page: number];
  jumpToLast: [];
  updateFilters: [filters: { search?: string; enabled?: string; sort?: string; order?: string }];
}>();

const { t } = useI18n();

const localSearchQuery = ref(props.autoscalerFilters.search);

watchDebounced(
  localSearchQuery,
  (newValue) => {
    emit('updateFilters', { search: newValue });
    emit('filtersChanged');
  },
  { debounce: 300 },
);

const searchQuery = computed({
  get: () => localSearchQuery.value,
  set: (value: string) => {
    localSearchQuery.value = value;
  },
});

const sortBy = computed(() => props.autoscalerFilters.sort);
const sortReverse = computed(() => props.autoscalerFilters.order === 'desc');

function updateSort(value: string | number | boolean | bigint | Record<string, any> | null) {
  if (typeof value === 'string') {
    emit('updateFilters', { sort: value });
    emit('filtersChanged');
  }
}

function updateSortOrder(descending: boolean) {
  emit('updateFilters', { order: descending ? 'desc' : 'asc' });
  emit('filtersChanged');
}

function toggleSort(column: string) {
  emit('updateFilters', { sort: column, order: column === sortBy.value && !sortReverse.value ? 'desc' : 'asc' });
  emit('filtersChanged');
}

const sortOptions = computed<SelectOption[]>(() => [
  { value: 'status', text: t('admin.settings.autoscalers.sort.status') },
  { value: 'id', text: t('admin.settings.autoscalers.sort.id') },
  { value: 'name', text: t('admin.settings.autoscalers.sort.name') },
  { value: 'last_contact', text: t('admin.settings.autoscalers.sort.last_contact') },
]);

const hasActiveFilters = computed(() => {
  return searchQuery.value !== '';
});

function clearFilters() {
  searchQuery.value = '';
}

const displayedAutoscalers = computed(() => {
  if (!props.autoscalers) return [];
  return props.autoscalers;
});

const totalPages = computed(() => {
  if (props.hasMore) {
    return props.currentPage + 1;
  }
  return props.currentPage;
});
</script>
