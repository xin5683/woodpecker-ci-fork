<template>
  <button
    type="button"
    class="relative flex flex-col justify-center overflow-hidden rounded-md border bg-background pl-3 pr-2 text-left transition-opacity focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
    :class="{
      'border-border':
        cell.state === 'passed' || cell.state === 'pending' || cell.state === 'cancelled' || cell.state === 'warning',
      'bg-[color-mix(in_srgb,var(--graph-failed)_9%,var(--background))] border-[color-mix(in_srgb,var(--graph-failed)_45%,var(--border))]':
        cell.state === 'failed',
      'graph-pulse border-[var(--graph-running)]': cell.state === 'running',
      'border-[var(--graph-waiting)]': cell.state === 'waiting',
      'border-dashed border-border': cell.state === 'skipped',
      'ring-2 ring-primary': selected,
      'opacity-20': dimmed,
    }"
    :style="{ width: `${GRID.cardWidth}px`, height: `${GRID.cardHeight}px` }"
    :data-state="cell.state"
    :data-pid="cell.step.pid"
    :title="tooltip"
    @click="emit('select', cell.step.pid)"
    @mouseenter="emit('hover', cell.step.pid)"
    @mouseleave="emit('hover', null)"
    @focus="emit('hover', cell.step.pid)"
    @blur="emit('hover', null)"
  >
    <span
      v-if="cell.state !== 'skipped'"
      class="absolute inset-y-0 left-0 w-[3px]"
      :style="{ backgroundColor: `var(--graph-${cell.state})` }"
    ></span>
    <span class="flex items-center gap-1.5">
      <PipelineGraphStateIcon :state="cell.state" :size="14" />
      <span
        data-testid="graph-card-name"
        class="truncate text-sm font-semibold leading-tight"
        :class="{ 'text-muted-foreground': cell.state === 'pending' || cell.state === 'skipped' }"
      >
        {{ cell.step.name }}
      </span>
      <PipelineCacheStepMarker v-if="cell.step.type === StepType.Cache" class="shrink-0" />
    </span>
    <span
      class="truncate pl-5 text-xs leading-tight text-muted-foreground"
      :style="cell.state === 'running' ? { color: 'var(--graph-running)' } : undefined"
    >
      {{ subline }}
    </span>
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import PipelineCacheStepMarker from '../PipelineCacheStepMarker.vue';
import PipelineGraphStateIcon from './PipelineGraphStateIcon.vue';
import { useGraphStepText } from './useGraphStepText';
import { StepType } from '~/lib/api/types';
import { GRID } from '~/lib/pipeline-graph-layout';
import type { GraphCell, GraphNeed } from '~/lib/pipeline-graph-model';

const props = defineProps<{
  cell: GraphCell;
  needs?: readonly GraphNeed[];
  selected: boolean;
  dimmed: boolean;
  // Unix seconds.
  now: number;
}>();

const emit = defineEmits<{
  select: [pid: number];
  hover: [pid: number | null];
}>();

const { t } = useI18n();
const { skipReasonText, progressText } = useGraphStepText();

// A reason stays out of the card, where it could only be cut off: the workflow lists
// the reasons beneath its graph and the tooltip carries the one of this step.
const skipReason = computed(() => (props.cell.state === 'skipped' ? skipReasonText(props.cell, props.needs) : ''));

const subline = computed(() => {
  const progress = progressText(props.cell, props.now);
  if (progress) {
    return progress;
  }
  return skipReason.value ? t('repo.pipeline.status.skipped') : '';
});

// Both lines of a card can be cut off, so the tooltip carries them in full.
const tooltip = computed(() => [props.cell.step.name, skipReason.value || subline.value].filter(Boolean).join('\n'));
</script>

<style scoped>
.graph-pulse {
  animation: graph-card-pulse 1.6s ease-in-out infinite;
}

@keyframes graph-card-pulse {
  0%,
  100% {
    outline: 0 solid color-mix(in srgb, var(--graph-running) 45%, transparent);
  }
  50% {
    outline: 4px solid color-mix(in srgb, var(--graph-running) 0%, transparent);
  }
}

@media (prefers-reduced-motion: reduce) {
  .graph-pulse {
    animation: none;
    outline: 2px solid color-mix(in srgb, var(--graph-running) 35%, transparent);
  }
}
</style>
