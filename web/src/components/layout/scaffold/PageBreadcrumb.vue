<template>
  <span
    data-testid="page-breadcrumb"
    class="flex min-w-0 items-center gap-1.5 text-xs leading-4 font-normal whitespace-nowrap text-muted-foreground pointer-coarse:-my-1 pointer-coarse:leading-8"
  >
    <template v-for="(item, index) in items" :key="index">
      <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
      <span v-if="index > 0" class="shrink-0" aria-hidden="true">/</span>
      <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
      <component
        :is="item.to ? RouterLink : 'span'"
        :to="item.to"
        class="block min-w-0! truncate pointer-coarse:min-h-8! pointer-coarse:leading-8"
        :title="item.label"
        :class="[
          { 'hover:text-foreground hover:underline hover:decoration-primary': item.to },
          index === items.length - 1 ? 'shrink' : 'shrink-[20]',
        ]"
      >
        {{ item.label }}
      </component>
    </template>
    <slot />
  </span>
</template>

<script lang="ts" setup>
import type { RouteLocationRaw } from 'vue-router';
import { RouterLink } from 'vue-router';

defineProps<{
  items: { label: string; to?: RouteLocationRaw }[];
}>();
</script>
