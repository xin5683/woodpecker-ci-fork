<template>
  <div
    data-slot="toast-alert"
    :class="cn(toastAlertVariants({ variant, compact: !description }), props.class, 'cursor-pointer')"
    :data-compact="description ? undefined : ''"
    :role="variant === 'error' ? 'alert' : 'status'"
    @click="handleClick"
  >
    <Icon :name="toastIcons[variant]" class="size-4 shrink-0" :class="{ 'self-start': description }" />
    <div class="grid gap-0.5 flex-1 min-w-0">
      <div class="flex items-center gap-2 min-w-0">
        <div data-slot="toast-title" class="font-medium leading-none tracking-tight min-w-0">{{ title }}</div>
        <span
          v-if="count > 1"
          data-slot="toast-count"
          class="shrink-0 text-xs leading-none text-muted-foreground tabular-nums"
        >
          ×{{ count }}
        </span>
        <button
          v-if="action"
          type="button"
          data-slot="toast-action"
          class="shrink-0 rounded px-1 -mx-1 font-medium underline underline-offset-2 text-foreground hover:text-primary focus-visible:ring-2 focus-visible:ring-ring outline-hidden"
          @click.stop="runAction"
        >
          {{ action.label }}
        </button>
        <!-- Lives in the title row so it appearing does not change the height sonner measured. -->
        <ToastCloseAll />
      </div>
      <div
        v-if="description"
        data-slot="toast-description"
        class="text-sm text-muted-foreground break-words flex items-start gap-1"
        :class="{ 'text-destructive/90': variant === 'error' }"
      >
        <!-- Server errors can list several problems, one per line; a long list scrolls. -->
        <span class="flex-1 max-h-60 overflow-y-auto">
          <span v-if="isHtmlDescription" v-html="sanitizedDescription" />
          <span v-else class="whitespace-pre-line">{{ description }}</span>
        </span>
        <button
          type="button"
          class="shrink-0 p-0.5 rounded hover:bg-black/10 dark:hover:bg-white/10 transition-colors"
          :title="isActive() ? $t('copied') : $t('copy')"
          @click.stop="copy(plainTextDescription)"
        >
          <Icon :name="isActive() ? 'ph:check' : 'ph:copy'" class="size-3" />
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { HTMLAttributes } from 'vue';
import { computed } from 'vue';
import DOMPurify from 'dompurify';

import Icon from '~/components/atomic/Icon.vue';
import ToastCloseAll from '~/components/layout/ToastCloseAll.vue';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import { cn } from '~/lib/utils';

import type { ToastAction, ToastVariant } from '.';
import { toastAlertVariants, toastIcons } from '.';

const props = withDefaults(
  defineProps<{
    class?: HTMLAttributes['class'];
    variant?: ToastVariant;
    title: string;
    description?: string;
    count?: number;
    action?: ToastAction;
  }>(),
  {
    variant: 'default',
    count: 1,
  },
);

const emit = defineEmits<{
  (e: 'closeToast'): void;
}>();

const { isActive, copy } = useActionFeedback();

function handleClick() {
  emit('closeToast');
}

function runAction() {
  props.action?.onClick();
  emit('closeToast');
}

// Detect HTML content using a proper regex that matches HTML tags
const isHtmlDescription = computed(() => {
  return props.description ? /<[a-z][\s\S]*>/i.test(props.description) : false;
});

// Sanitize HTML to prevent XSS attacks while allowing safe tags like <a>
const sanitizedDescription = computed(() => {
  if (!props.description) return '';
  return DOMPurify.sanitize(props.description, {
    ALLOWED_TAGS: ['a', 'strong', 'em', 'b', 'i', 'br'],
    ALLOWED_ATTR: ['href', 'class', 'target', 'rel'],
  });
});

// Get plain text from description (strip HTML tags)
const plainTextDescription = computed(() => {
  if (!props.description) return '';
  // Strip HTML tags for copying
  return props.description.replace(/<[^>]*>/g, '');
});
</script>
