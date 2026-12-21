<template>
  <CheckboxRoot
    data-slot="checkbox"
    :id="props.id"
    :disabled="props.disabled"
    :model-value="props.checked"
    :class="
      cn(
        'peer group/checkbox -m-[5px] inline-flex size-[24px] shrink-0 items-center justify-center rounded-[4px] outline-none disabled:cursor-not-allowed disabled:opacity-50',
        props.class,
      )
    "
    @update:model-value="(val: boolean | 'indeterminate') => emits('update:checked', val)"
  >
    <span
      class="bg-background border-input dark:border-muted-foreground/60 group-data-[state=checked]/checkbox:bg-foreground group-data-[state=checked]/checkbox:text-background group-data-[state=checked]/checkbox:border-foreground group-data-[state=indeterminate]/checkbox:bg-foreground group-data-[state=indeterminate]/checkbox:text-background group-data-[state=indeterminate]/checkbox:border-foreground group-focus-visible/checkbox:border-ring group-focus-visible/checkbox:ring-ring/50 group-aria-invalid/checkbox:border-destructive flex size-4 items-center justify-center rounded-[4px] border shadow-xs transition-all group-focus-visible/checkbox:ring-[3px]"
    >
      <CheckboxIndicator data-slot="checkbox-indicator" class="grid place-content-center text-current transition-none">
        <slot>
          <PhCheck class="size-3.5" weight="bold" />
        </slot>
      </CheckboxIndicator>
    </span>
  </CheckboxRoot>
</template>

<script setup lang="ts">
import type { HTMLAttributes } from 'vue';
import { PhCheck } from '@phosphor-icons/vue';
import { CheckboxIndicator, CheckboxRoot } from 'reka-ui';
import { cn } from '~/lib/utils';

const props = defineProps<{
  class?: HTMLAttributes['class'];
  checked?: boolean | 'indeterminate';
  disabled?: boolean;
  id?: string;
}>();

const emits = defineEmits<{
  'update:checked': [value: boolean | 'indeterminate'];
}>();
</script>
