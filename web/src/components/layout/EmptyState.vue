<template>
  <div
    data-testid="empty-state"
    class="flex flex-col items-center justify-center gap-3 rounded-md border border-dashed border-border px-6 py-12 text-center"
  >
    <Icon v-if="icon" :name="icon" class="size-8 text-muted-foreground" aria-hidden="true" />
    <div class="max-w-prose space-y-1">
      <p class="text-base font-medium text-foreground">{{ title }}</p>
      <p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p>
    </div>
    <div v-if="$slots.default" class="mt-1 flex flex-wrap items-center justify-center gap-2">
      <slot />
    </div>
  </div>
</template>

<script lang="ts" setup>
import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';

defineProps<{
  title: string;
  description?: string;
  icon?: IconNames;
}>();
</script>
