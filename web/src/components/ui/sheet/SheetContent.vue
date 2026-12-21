<template>
  <DialogPortal>
    <SheetOverlay :class="overlayClass" />
    <DialogContent
      data-slot="sheet-content"
      :class="
        cn(
          'bg-background data-[state=open]:animate-in data-[state=closed]:animate-out fixed z-50 flex flex-col gap-4 shadow-lg transition ease-in-out',
          subtle
            ? 'data-[state=open]:fade-in-0 data-[state=closed]:fade-out-0 data-[state=closed]:duration-100 data-[state=open]:duration-150'
            : 'data-[state=closed]:duration-200 data-[state=open]:duration-300',
          side === 'right' &&
            (subtle
              ? 'data-[state=closed]:slide-out-to-right-2 data-[state=open]:slide-in-from-right-2'
              : 'data-[state=closed]:slide-out-to-right data-[state=open]:slide-in-from-right'),
          side === 'right' && 'inset-y-0 right-0 h-full w-3/4 border-l sm:max-w-sm',
          side === 'left' &&
            (subtle
              ? 'data-[state=closed]:slide-out-to-left-2 data-[state=open]:slide-in-from-left-2'
              : 'data-[state=closed]:slide-out-to-left data-[state=open]:slide-in-from-left'),
          side === 'left' && 'inset-y-0 left-0 h-full w-3/4 border-r sm:max-w-sm',
          side === 'top' &&
            'data-[state=closed]:slide-out-to-top data-[state=open]:slide-in-from-top inset-x-0 top-0 h-auto border-b',
          side === 'bottom' &&
            'data-[state=closed]:slide-out-to-bottom data-[state=open]:slide-in-from-bottom inset-x-0 bottom-0 h-auto border-t',
          props.class,
        )
      "
      v-bind="{ ...forwarded, ...$attrs }"
    >
      <slot />

      <DialogClose
        class="ring-offset-background focus:ring-ring data-[state=open]:bg-secondary absolute top-3 right-3 inline-flex size-[32px] items-center justify-center rounded-md opacity-70 transition-opacity hover:bg-accent hover:opacity-100 focus:ring-2 focus:ring-offset-2 focus:outline-hidden disabled:pointer-events-none"
      >
        <PhX class="size-4" />
        <span class="sr-only">{{ $t('close') }}</span>
      </DialogClose>
    </DialogContent>
  </DialogPortal>
</template>

<script setup lang="ts">
import type { DialogContentEmits, DialogContentProps } from 'reka-ui';
import type { HTMLAttributes } from 'vue';
import { reactiveOmit } from '@vueuse/core';
import { PhX } from '@phosphor-icons/vue';
import { DialogClose, DialogContent, DialogPortal, useForwardPropsEmits } from 'reka-ui';
import { cn } from '~/lib/utils';
import SheetOverlay from './SheetOverlay.vue';

interface SheetContentProps extends DialogContentProps {
  class?: HTMLAttributes['class'];
  side?: 'top' | 'right' | 'bottom' | 'left';
  // A short fade with a small nudge instead of sliding the whole panel in.
  subtle?: boolean;
  overlayClass?: HTMLAttributes['class'];
}

defineOptions({
  inheritAttrs: false,
});

const props = withDefaults(defineProps<SheetContentProps>(), {
  side: 'right',
});
const emits = defineEmits<DialogContentEmits>();

const delegatedProps = reactiveOmit(props, 'class', 'side', 'subtle', 'overlayClass');

const forwarded = useForwardPropsEmits(delegatedProps, emits);
</script>
