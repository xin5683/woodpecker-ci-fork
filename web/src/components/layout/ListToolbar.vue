<template>
  <div data-testid="list-toolbar" class="@container/toolbar flex w-full flex-wrap items-center gap-2">
    <fieldset class="contents" :disabled="disabled">
      <SearchInput
        v-if="search !== undefined"
        :model-value="search"
        :placeholder="searchPlaceholder ?? $t('search')"
        class="min-w-0 w-full flex-1 basis-40 md:w-72 md:flex-none md:basis-auto [&_input]:h-8"
        @update:model-value="$emit('update:search', $event)"
      />

      <template v-if="$slots.filters">
        <component :is="useSheet ? Sheet : Popover" v-model:open="filtersOpen">
          <component :is="useSheet ? SheetTrigger : PopoverTrigger" as-child>
            <Button
              variant="outline"
              size="sm"
              class="px-2.5"
              :class="filterButtonClass(filterCount > 0)"
              :aria-label="$t('list_toolbar.filter_count', { count: filterCount })"
              data-testid="list-toolbar-filter"
            >
              <Badge
                v-if="filterCount > 0"
                variant="secondary"
                class="size-4 justify-center rounded-sm border-0 p-0 font-normal sm:mr-2"
              >
                {{ filterCount }}
              </Badge>
              <Icon v-else name="filter" class="size-4 sm:mr-2" />
              <!-- icon only on phones, so the search field keeps room for its prompt -->
              <span class="max-sm:sr-only">{{ $t('filter') }}</span>
            </Button>
          </component>
          <component
            :is="useSheet ? SheetContent : PopoverContent"
            :side="useSheet ? 'bottom' : undefined"
            :class="useSheet ? 'max-h-[80dvh] overflow-y-auto' : 'w-auto max-w-[calc(100vw-2rem)] space-y-3'"
            align="start"
          >
            <SheetHeader v-if="useSheet">
              <SheetTitle>{{ $t('filter') }}</SheetTitle>
              <SheetDescription class="sr-only">{{ $t('list_toolbar.filter_desc') }}</SheetDescription>
            </SheetHeader>
            <div class="flex flex-wrap items-center gap-2" :class="{ 'px-4 pb-4': useSheet }">
              <slot name="filters" />
            </div>
            <div v-if="filterCount > 0" :class="{ 'px-4 pb-4': useSheet }">
              <Button variant="outline" size="sm" @click="clearFilters">{{ $t('clear_filters') }}</Button>
            </div>
          </component>
        </component>
      </template>

      <slot name="quick" />

      <div v-if="$slots.view || $slots.actions" class="flex flex-wrap items-center gap-2 md:ml-auto">
        <slot name="view" />
        <slot name="actions" />
      </div>

      <div
        v-if="chips.length > 0"
        role="group"
        :aria-label="$t('list_toolbar.active_filters')"
        class="flex basis-full flex-wrap items-center gap-1"
        data-testid="list-toolbar-chips"
      >
        <Button
          v-for="chip in chips"
          :key="chip.id"
          variant="secondary"
          size="sm"
          class="h-6 max-w-64 gap-1 px-2 text-xs font-normal"
          :class="chip.class"
          :aria-label="$t('list_toolbar.remove_filter', { filter: chip.label })"
          @click="$emit('removeChip', chip.id)"
        >
          <span class="truncate">{{ chip.label }}</span>
          <Icon name="close" class="size-3 shrink-0" />
        </Button>
        <Button v-if="chips.length > 1" variant="ghost" size="sm" class="h-6 px-2 text-xs" @click="clearFilters">
          {{ $t('clear_filters') }}
        </Button>
      </div>
    </fieldset>
  </div>
</template>

<script lang="ts" setup>
import { useMediaQuery } from '@vueuse/core';
import { ref } from 'vue';

import Icon from '~/components/atomic/Icon.vue';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import SearchInput from '~/components/ui/input/SearchInput.vue';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from '~/components/ui/sheet';
import { Popover, PopoverContent, PopoverTrigger } from '~/components/ui/popover';
import { filterButtonClass } from '~/lib/utils';

withDefaults(
  defineProps<{
    search?: string;
    searchPlaceholder?: string;
    filterCount?: number;
    // The list these controls work on failed to load.
    disabled?: boolean;
    // Active filters, each removable, so a shared link shows what it applied.
    chips?: { id: string; label: string; class?: string }[];
  }>(),
  { search: undefined, searchPlaceholder: undefined, filterCount: 0, chips: () => [] },
);

const emit = defineEmits<{
  (event: 'update:search', value: string): void;
  (event: 'clearFilters'): void;
  (event: 'removeChip', id: string): void;
}>();

const useSheet = useMediaQuery('(max-width: 47.99rem)');
const filtersOpen = ref(false);

function clearFilters() {
  emit('clearFilters');
  filtersOpen.value = false;
}
</script>
