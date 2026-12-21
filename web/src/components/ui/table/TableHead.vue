<template>
  <th
    data-slot="table-head"
    scope="col"
    :aria-sort="ariaSort"
    :class="
      cn(
        'ui-label text-muted-foreground h-10 px-3 text-xs text-left align-middle font-medium whitespace-nowrap [&:has([role=checkbox])]:pr-0 *:[[role=checkbox]]:translate-y-[2px]',
        props.class,
      )
    "
  >
    <TableSortButton v-if="sortable" :sorted="sorted" @click="emit('sort')"><slot /></TableSortButton>
    <slot v-else />
  </th>
</template>

<script setup lang="ts">
import type { HTMLAttributes } from 'vue';
import { computed } from 'vue';
import { cn } from '~/lib/utils';

import TableSortButton from './TableSortButton.vue';

const props = defineProps<{
  class?: HTMLAttributes['class'];
  sortable?: boolean;
  sorted?: false | 'asc' | 'desc';
}>();

const emit = defineEmits<{
  sort: [];
}>();

const ariaSort = computed(() => {
  if (props.sorted === 'asc') return 'ascending';
  if (props.sorted === 'desc') return 'descending';
  return props.sortable ? 'none' : undefined;
});
</script>
