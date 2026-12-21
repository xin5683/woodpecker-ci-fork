<template>
  <button
    type="button"
    data-slot="table-sort-button"
    class="ui-label -mx-1 inline-flex items-center gap-1 rounded-sm px-1 font-medium whitespace-nowrap outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
    :class="{ 'text-foreground': sorted }"
  >
    <slot />
    <PhArrowUp v-if="sorted === 'asc'" class="size-3.5 shrink-0" aria-hidden="true" />
    <PhArrowDown v-else-if="sorted === 'desc'" class="size-3.5 shrink-0" aria-hidden="true" />
    <PhArrowsDownUp v-else class="size-3.5 shrink-0 opacity-50" aria-hidden="true" />
  </button>
</template>

<script setup lang="ts">
import { PhArrowDown, PhArrowsDownUp, PhArrowUp } from '@phosphor-icons/vue';

defineProps<{
  sorted?: false | 'asc' | 'desc';
}>();
</script>
