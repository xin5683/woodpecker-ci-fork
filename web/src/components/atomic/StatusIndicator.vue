<template>
  <span class="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium" :class="tones[tone].color" :title="label">
    <Icon :name="tones[tone].icon" class="size-4 shrink-0" aria-hidden="true" />
    <span :class="{ 'sr-only': hideLabel }">{{ label }}</span>
  </span>
</template>

<script lang="ts" setup>
import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';

export type StatusTone = 'ok' | 'warn' | 'bad' | 'off';

defineProps<{
  tone: StatusTone;
  label: string;
  // Keeps the name for assistive technology where the row has no room for the text;
  // the icon still differs by shape, so the status never rests on colour alone.
  hideLabel?: boolean;
}>();

const tones: Record<StatusTone, { icon: IconNames; color: string }> = {
  ok: { icon: 'status-success', color: 'text-status-success' },
  warn: { icon: 'ph:warning', color: 'text-status-warning' },
  bad: { icon: 'status-failure', color: 'text-status-failure' },
  off: { icon: 'pause', color: 'text-muted-foreground' },
};
</script>
