<template>
  <div class="overflow-hidden rounded-md border border-border bg-card" aria-hidden="true" data-testid="list-skeleton">
    <div v-if="header" class="hidden h-[35px] items-center gap-6 border-b border-border px-2 md:flex">
      <Skeleton v-for="column in COLUMNS" :key="column" class="h-3 w-16" />
    </div>
    <div
      v-for="row in rows"
      :key="row"
      data-row
      class="flex h-[43px] items-center gap-3 border-b border-border px-2 last:border-b-0 max-md:h-[97px] max-md:flex-wrap max-md:content-center max-md:px-3"
    >
      <Skeleton class="h-4 w-1/4 max-w-64 max-md:w-2/3" />
      <Skeleton v-for="column in COLUMNS - 1" :key="column" class="h-3 flex-1 max-md:w-1/3 max-md:flex-none" />
    </div>
  </div>
</template>

<script lang="ts" setup>
import { Skeleton } from '~/components/ui/skeleton';

withDefaults(defineProps<{ rows?: number; header?: boolean }>(), { rows: 5, header: true });

const COLUMNS = 4;
</script>
