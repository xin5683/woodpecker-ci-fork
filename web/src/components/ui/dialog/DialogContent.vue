<template>
  <DialogPortal>
    <DialogOverlay />
    <DialogContent
      data-slot="dialog-content"
      aria-modal="true"
      v-bind="{ ...forwarded, ...$attrs }"
      :class="
        cn(
          'bg-surface-raised data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 fixed top-[50%] left-[50%] z-50 grid max-h-[calc(100dvh-2rem)] overflow-y-auto w-full max-w-[calc(100%-2rem)] translate-x-[-50%] translate-y-[-50%] gap-4 rounded-lg border p-6 shadow-lg duration-200 sm:max-w-lg',
          props.class,
        )
      "
      @close-auto-focus="restoreMenuTriggerFocus"
    >
      <slot />

      <DialogClose
        class="ring-offset-background focus:ring-ring data-[state=open]:bg-accent data-[state=open]:text-muted-foreground absolute top-3 right-3 inline-flex size-[32px] items-center justify-center rounded-md opacity-70 transition-opacity hover:bg-accent hover:opacity-100 focus:ring-2 focus:ring-offset-2 focus:outline-hidden disabled:pointer-events-none [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4"
      >
        <PhX />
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
import { restoreMenuTriggerFocus } from '~/lib/dialog-focus';
import { cn } from '~/lib/utils';
import DialogOverlay from './DialogOverlay.vue';

defineOptions({ inheritAttrs: false });

const props = defineProps<DialogContentProps & { class?: HTMLAttributes['class'] }>();
const emits = defineEmits<DialogContentEmits>();

const delegatedProps = reactiveOmit(props, 'class');

const forwarded = useForwardPropsEmits(delegatedProps, emits);
</script>

<style scoped>
[data-slot='dialog-content']:has(> form) {
  grid-template-rows: auto minmax(0, 1fr);
  overflow: hidden;
}

[data-slot='dialog-content'] > :deep(form) {
  min-height: 0;
  overflow-y: auto;
  margin: 0 -1.5rem -1.5rem;
  padding: 0 1.5rem 1.5rem;
}

[data-slot='dialog-content'] :deep([data-slot='dialog-footer']),
[data-slot='dialog-content'] :deep(form > div:last-child:has(button[type='submit'])) {
  position: sticky;
  bottom: -1.5rem;
  z-index: 1;
  margin-inline: -1.5rem;
  margin-bottom: -1.5rem;
  padding: 1rem 1.5rem 1.5rem;
  border-top: 1px solid var(--border);
  background: var(--surface-raised, var(--background));
}
</style>
