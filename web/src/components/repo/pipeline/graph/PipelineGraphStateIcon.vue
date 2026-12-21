<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 16 16"
    role="img"
    :aria-label="labels[state]"
    :style="{ color: `var(--graph-${state})` }"
    class="shrink-0"
  >
    <template v-if="state === 'passed'">
      <circle cx="8" cy="8" r="8" fill="currentColor" />
      <path
        d="M4.6 8.3l2.2 2.2 4.6-4.8"
        fill="none"
        style="stroke: var(--graph-glyph)"
        stroke-width="1.8"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    </template>
    <template v-else-if="state === 'failed'">
      <circle cx="8" cy="8" r="8" fill="currentColor" />
      <path
        d="M5.4 5.4l5.2 5.2M10.6 5.4l-5.2 5.2"
        fill="none"
        style="stroke: var(--graph-glyph)"
        stroke-width="1.8"
        stroke-linecap="round"
      />
    </template>
    <template v-else-if="state === 'running'">
      <circle cx="8" cy="8" r="6.6" fill="none" stroke="currentColor" stroke-width="2" opacity="0.3" />
      <path
        class="graph-spin"
        d="M8 1.4a6.6 6.6 0 0 1 6.6 6.6"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
      />
      <circle cx="8" cy="8" r="2.3" fill="currentColor" />
    </template>
    <template v-else-if="state === 'pending'">
      <circle cx="8" cy="8" r="6.6" fill="none" stroke="currentColor" stroke-width="2" />
    </template>
    <template v-else-if="state === 'skipped'">
      <circle cx="8" cy="8" r="6.6" fill="none" stroke="currentColor" stroke-width="2" stroke-dasharray="2.6 2" />
      <path d="M4.8 11.2l6.4-6.4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
    </template>
    <template v-else-if="state === 'warning'">
      <circle cx="8" cy="8" r="8" fill="currentColor" />
      <rect x="7" y="3.6" width="2" height="5.8" rx="1" style="fill: var(--graph-glyph)" />
      <circle cx="8" cy="11.6" r="1.15" style="fill: var(--graph-glyph)" />
    </template>
    <template v-else-if="state === 'cancelled'">
      <circle cx="8" cy="8" r="8" fill="currentColor" />
      <rect x="5.2" y="5.2" width="5.6" height="5.6" rx="1" style="fill: var(--graph-glyph)" />
    </template>
    <template v-else>
      <circle cx="8" cy="8" r="8" fill="currentColor" />
      <rect x="5.2" y="4.7" width="2" height="6.6" rx="0.6" style="fill: var(--graph-glyph)" />
      <rect x="8.8" y="4.7" width="2" height="6.6" rx="0.6" style="fill: var(--graph-glyph)" />
    </template>
  </svg>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import type { GraphState } from '~/lib/pipeline-graph-state';

withDefaults(
  defineProps<{
    state: GraphState;
    size?: number | string;
  }>(),
  { size: 14 },
);

const { t } = useI18n();

// Literal keys so the i18n linter can see every key is used.
const labels = computed<Record<GraphState, string>>(() => ({
  running: t('repo.pipeline.graph.state.running'),
  failed: t('repo.pipeline.graph.state.failed'),
  warning: t('repo.pipeline.graph.state.warning'),
  waiting: t('repo.pipeline.graph.state.waiting'),
  passed: t('repo.pipeline.graph.state.passed'),
  pending: t('repo.pipeline.graph.state.pending'),
  cancelled: t('repo.pipeline.graph.state.cancelled'),
  skipped: t('repo.pipeline.graph.state.skipped'),
}));
</script>

<style scoped>
.graph-spin {
  transform-box: view-box;
  transform-origin: 8px 8px;
  animation: graph-spin 1s linear infinite;
}

@keyframes graph-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .graph-spin {
    animation: none;
  }
}
</style>
