<template>
  <div class="space-y-2.5 p-3" aria-hidden="true" data-testid="log-skeleton">
    <div v-for="(width, index) in LINE_WIDTHS.slice(0, lines)" :key="index" class="flex items-center gap-3">
      <Skeleton class="h-3 w-6 shrink-0 md:w-8" />
      <Skeleton class="h-3" :style="{ width: `${width}%` }" />
    </div>
  </div>
</template>

<script lang="ts" setup>
import { Skeleton } from '~/components/ui/skeleton';

withDefaults(defineProps<{ lines?: number }>(), { lines: 12 });

const LINE_WIDTHS = [62, 44, 78, 36, 70, 54, 88, 40, 66, 48, 74, 58, 32, 82, 46, 68];
</script>
