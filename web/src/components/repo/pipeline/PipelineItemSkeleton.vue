<template>
  <div
    class="flex h-[43px] items-center gap-3 border-b border-border bg-card px-2 max-[1099px]:h-[62px] max-md:h-[64px] max-[1099px]:flex-wrap max-[1099px]:content-center max-md:content-center"
    aria-hidden="true"
    data-testid="pipeline-item-skeleton"
  >
    <Skeleton class="size-4 shrink-0 rounded-full" />
    <Skeleton class="hidden h-4 w-8 shrink-0 md:block" />
    <Skeleton class="h-4 min-w-0 flex-1 md:max-w-96" />
    <div class="flex items-center gap-4 max-md:w-full md:ml-auto">
      <Skeleton class="h-3 w-14" />
      <Skeleton class="h-3 w-16" />
      <Skeleton class="hidden h-3 w-14 md:block" />
      <Skeleton class="hidden h-3 w-24 xl:block" />
    </div>
  </div>
</template>

<script lang="ts" setup>
import { Skeleton } from '~/components/ui/skeleton';
</script>
