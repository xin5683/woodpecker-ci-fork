<template>
  <div class="flex min-h-0 flex-1 gap-[15px] overflow-hidden" aria-hidden="true" data-testid="pipeline-skeleton">
    <div class="hidden w-[calc(30%-4.5px)] shrink-0 space-y-2 md:block" data-testid="pipeline-skeleton-steps">
      <div class="flex h-[37px] items-center justify-between rounded-md border border-border bg-card px-3">
        <Skeleton class="h-4 w-20" />
        <Skeleton class="h-4 w-14" />
        <Skeleton class="h-4 w-24" />
      </div>
      <div class="rounded-md border border-border bg-card p-3">
        <div class="flex h-7 items-center justify-between">
          <Skeleton class="h-4 w-32" />
          <Skeleton class="h-3 w-12" />
        </div>
        <div v-for="step in 4" :key="step" class="flex h-7 items-center justify-between pl-5">
          <Skeleton class="h-3 w-28" />
          <Skeleton class="h-3 w-8" />
        </div>
      </div>
      <div v-for="workflow in 2" :key="workflow" class="rounded-md border border-border bg-card px-3 py-3">
        <Skeleton class="h-4 w-24" />
      </div>
    </div>
    <div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-md border border-border bg-card">
      <div class="flex h-[40px] shrink-0 items-center gap-3 border-b border-border px-3 max-md:h-[56px]">
        <Skeleton class="size-4 shrink-0 rounded-full" />
        <Skeleton class="h-4 w-32" />
        <Skeleton class="ml-auto h-4 w-20" />
      </div>
      <LogSkeleton :lines="16" />
    </div>
  </div>
</template>

<script lang="ts" setup>
import LogSkeleton from '~/components/log/LogSkeleton.vue';
import { Skeleton } from '~/components/ui/skeleton';
</script>
