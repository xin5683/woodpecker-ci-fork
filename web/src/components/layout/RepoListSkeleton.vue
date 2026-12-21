<template>
  <div class="flex w-full flex-col" aria-hidden="true" data-testid="repo-list-skeleton">
    <div
      v-for="row in rows"
      :key="row"
      data-row
      class="grid grid-cols-[1.25rem_minmax(0,1fr)_auto] items-center gap-2 border-b border-border bg-card px-2 py-1.5 max-sm:py-1 pointer-coarse:min-h-16"
    >
      <Skeleton class="size-4 justify-self-center rounded-full" />
      <div
        class="grid min-w-0 gap-0.5 min-[760px]:grid-cols-[minmax(0,1fr)_23rem] min-[760px]:items-center min-[760px]:gap-x-4"
      >
        <div class="flex h-4 items-center"><Skeleton class="h-3 w-48 max-w-full" /></div>
        <div class="row-start-2 flex h-4 items-center"><Skeleton class="h-3 w-2/3" /></div>
        <div class="flex items-center gap-2 min-[760px]:col-start-2 min-[760px]:row-span-2 min-[760px]:row-start-1">
          <Skeleton class="h-3 w-24" />
          <Skeleton class="h-3 w-16" />
        </div>
      </div>
      <Skeleton class="size-4 rounded-sm max-sm:hidden" />
    </div>
  </div>
</template>

<script lang="ts" setup>
import { Skeleton } from '~/components/ui/skeleton';

withDefaults(defineProps<{ rows?: number }>(), { rows: 12 });
</script>
