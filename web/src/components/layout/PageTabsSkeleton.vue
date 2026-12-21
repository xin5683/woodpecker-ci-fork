<template>
  <div class="order-2 flex min-w-0 flex-auto gap-0 overflow-hidden md:order-0 md:gap-1" aria-hidden="true">
    <span v-for="width in widths" :key="width" :class="tabItemClass">
      <span :class="tabLabelClass">
        <span class="flex h-[18px] items-center pointer-coarse:h-[24px]"
          ><Skeleton class="h-4" :style="{ width: `${width}px` }"
        /></span>
      </span>
    </span>
  </div>
</template>

<script lang="ts" setup>
import { Skeleton } from '~/components/ui/skeleton';
import { tabItemClass, tabLabelClass } from '~/components/ui/tabs';

withDefaults(defineProps<{ widths?: number[] }>(), { widths: () => [54, 56, 48, 72] });
</script>
