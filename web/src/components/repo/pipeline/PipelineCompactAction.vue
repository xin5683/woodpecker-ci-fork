<!--
  A page action for a bar too short for a full button: the artwork stays small while
  the box that takes the tap keeps its full size.
-->
<template>
  <button
    type="button"
    class="group flex h-10 shrink-0 items-center rounded-md outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed pointer-coarse:h-[44px]"
    :disabled="loading || disabled"
    :aria-busy="loading"
    :data-disabled="disabled || undefined"
  >
    <Button
      as="span"
      size="sm"
      :variant="variant"
      class="relative h-[32px] px-2.5 py-0 group-data-[disabled]:border-transparent group-data-[disabled]:bg-muted group-data-[disabled]:text-muted-foreground group-data-[disabled]:shadow-none"
    >
      <span class="inline-flex items-center gap-1" :class="{ invisible: loading }">
        {{ label }}
        <Icon v-if="chevron" name="chevron-down" class="size-3.5 shrink-0" />
      </span>
      <span v-if="loading" class="absolute inset-0 flex items-center justify-center">
        <Icon name="spinner" class="size-4 animate-spin" />
      </span>
    </Button>
  </button>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import type { ButtonVariants } from '~/components/ui/button';

defineProps<{
  label: string;
  variant?: ButtonVariants['variant'];
  loading?: boolean;
  disabled?: boolean;
  chevron?: boolean;
}>();
</script>
