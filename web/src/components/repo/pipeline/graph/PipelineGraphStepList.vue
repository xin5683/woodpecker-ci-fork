<!--
  A workflow's steps as a vertical list in dependency order, for screens too narrow
  to follow a graph sideways. Every step spells out what it needs and why it did not
  run, which the graph conveys with its edges.
-->
<template>
  <ol class="flex flex-col gap-1" data-testid="graph-step-list">
    <li v-for="row in rows" :key="row.cell.step.pid" :style="{ paddingLeft: `${row.indent * 0.75}rem` }">
      <button
        type="button"
        class="flex min-h-11 w-full items-start gap-2 rounded-md border border-border bg-background px-2.5 py-1.5 text-left transition-opacity focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        :class="{
          'border-dashed': row.cell.state === 'skipped',
          'bg-[color-mix(in_srgb,var(--graph-failed)_9%,var(--background))]': row.cell.state === 'failed',
          'ring-2 ring-primary': selectedStepId === row.cell.step.pid,
          'opacity-20': dimmed(row.cell.step.pid),
        }"
        :data-state="row.cell.state"
        :data-pid="row.cell.step.pid"
        @click="emit('select', row.cell.step.pid)"
      >
        <PipelineGraphStateIcon :state="row.cell.state" :size="16" class="mt-0.5 shrink-0" />
        <span class="min-w-0 flex-1">
          <span class="flex items-baseline justify-between gap-2">
            <span
              class="min-w-0 wrap-anywhere text-sm font-semibold"
              :class="{ 'text-muted-foreground': row.cell.state === 'pending' || row.cell.state === 'skipped' }"
            >
              {{ row.cell.step.name }}
            </span>
            <span v-if="row.progress" class="shrink-0 text-xs tabular-nums text-muted-foreground">
              {{ row.progress }}
            </span>
          </span>
          <span v-if="row.skipReason" class="block text-xs text-muted-foreground" data-testid="graph-skip-reason">
            {{ row.skipReason }}
          </span>
          <span
            v-if="row.needs"
            class="block wrap-anywhere text-xs text-muted-foreground"
            data-testid="graph-step-needs"
          >
            {{ t('repo.pipeline.graph.depends_on', { steps: row.needs }) }}
          </span>
        </span>
      </button>
    </li>
  </ol>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import PipelineGraphStateIcon from './PipelineGraphStateIcon.vue';
import { useGraphStepText } from './useGraphStepText';
import type { GraphNeed, GraphVariant } from '~/lib/pipeline-graph-model';

const props = defineProps<{
  variant: GraphVariant;
  needs?: readonly GraphNeed[];
  selectedStepId: number | null;
  dimmed: (pid: number) => boolean;
  // Unix seconds.
  now: number;
}>();

const emit = defineEmits<{
  select: [pid: number];
}>();

const MAX_INDENT = 3;

const { t } = useI18n();
const { skipReasonText, progressText } = useGraphStepText();

const rows = computed(() => {
  const names = new Map(props.variant.cells.map((cell) => [cell.step.pid, cell.step.name]));
  return props.variant.cells
    .toSorted((a, b) => a.position.column - b.position.column || a.position.row - b.position.row)
    .map((cell) => ({
      cell,
      indent: Math.min(cell.position.column, MAX_INDENT),
      progress: progressText(cell, props.now),
      skipReason: cell.state === 'skipped' ? skipReasonText(cell, props.needs) : '',
      needs: props.variant.edges
        .filter((edge) => edge.to === cell.step.pid)
        .map((edge) => names.get(edge.from))
        .join(', '),
    }));
});
</script>
