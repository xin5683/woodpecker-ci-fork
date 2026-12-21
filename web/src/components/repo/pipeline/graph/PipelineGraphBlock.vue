<template>
  <section class="flex flex-col gap-2" data-testid="graph-block">
    <div data-testid="graph-block-heading" class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <button
        type="button"
        data-testid="graph-block-header"
        class="flex min-w-0 flex-wrap items-center gap-2 rounded-md px-1 py-1 text-left hover:bg-accent/50 pointer-coarse:min-h-[44px]! focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        :aria-expanded="!collapsed"
        :title="collapsed ? t('repo.pipeline.graph.expand') : t('repo.pipeline.graph.collapse')"
        @click="emit('toggle')"
      >
        <Icon name="chevron-right" class="h-4 w-4 shrink-0 transition-transform" :class="{ 'rotate-90': !collapsed }" />
        <PipelineGraphStateIcon :state="block.state" :size="16" />
        <span class="font-semibold">{{ block.name }}</span>
        <span class="text-xs text-muted-foreground">
          {{ t('repo.pipeline.graph.steps_done', { done: block.done, total: block.total }) }}
        </span>
        <span
          v-if="block.failed > 0"
          class="rounded-full px-2 py-0.5 text-xs font-medium text-foreground"
          :style="{ backgroundColor: 'color-mix(in srgb, var(--graph-failed) 22%, transparent)' }"
        >
          {{ t('repo.pipeline.graph.failed_count', { count: block.failed }) }}
        </span>
        <span
          v-for="need in block.needs"
          :key="need.name"
          data-testid="graph-need"
          class="flex items-center gap-1 rounded-full border border-border px-2 py-0.5 text-xs text-muted-foreground"
        >
          {{ t('repo.pipeline.graph.needs') }}
          <PipelineGraphStateIcon :state="need.state" :size="12" />
          {{ need.name }}
        </span>
      </button>
      <PipelineGraphApprovalControls
        v-if="approval && !block.isMatrix && headerGate"
        :repo-id="approval.repoId"
        :pipeline-number="approval.pipelineNumber"
        :workflow="headerGate"
        :can-approve="approval.canApprove(headerGate.id)"
        :now="now"
        @updated="emit('approvalUpdated')"
      />
    </div>

    <template v-if="!collapsed">
      <template v-for="variant in nonEmptyVariants" :key="variant.workflow.id">
        <div data-testid="graph-variant" class="flex flex-col gap-1 pl-1">
          <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
          <div v-if="block.isMatrix" class="flex flex-wrap items-center gap-1">
            <span
              v-for="item in variant.label"
              :key="item.key"
              class="rounded bg-muted px-1.5 py-0.5 font-mono text-xs leading-tight text-muted-foreground"
            >
              {{ item.key }}=<span class="font-semibold" :style="{ color: matrixValueColor(item.value) }">{{
                item.value
              }}</span>
            </span>
            <PipelineGraphApprovalControls
              v-if="approval && isPendingGate(variant.workflow)"
              class="ml-2"
              :repo-id="approval.repoId"
              :pipeline-number="approval.pipelineNumber"
              :workflow="variant.workflow"
              :can-approve="approval.canApprove(variant.workflow.id)"
              :now="now"
              @updated="emit('approvalUpdated')"
            />
          </div>
          <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
          <PipelineGraphStepList
            v-if="layout === 'list'"
            :variant="variant"
            :needs="block.needs"
            :selected-step-id="selectedStepId"
            :dimmed="dimmed"
            :now="now"
            @select="(pid) => emit('select', pid)"
          />
          <div v-else class="overflow-x-auto pb-1" data-graph-scroll>
            <div
              class="relative"
              :style="{
                width: `${variantSize(variant.columns, variant.rows, variant.lanes).width}px`,
                height: `${variantSize(variant.columns, variant.rows, variant.lanes).height}px`,
              }"
            >
              <svg class="pointer-events-none absolute inset-0 h-full w-full overflow-visible" aria-hidden="true">
                <path
                  v-for="edge in variant.edges"
                  :key="`${edge.from}-${edge.to}`"
                  :data-edge="`${edge.from}-${edge.to}`"
                  :d="variant.edgePaths.get(`${edge.from}-${edge.to}`)"
                  fill="none"
                  class="graph-edge"
                  :class="{
                    'edge-running': edge.kind === 'running',
                    'edge-failure': edge.kind === 'failure',
                    'edge-highlight': highlightedEdges.has(`${edge.from}-${edge.to}`),
                    'edge-dimmed': edgesDimmed && !highlightedEdges.has(`${edge.from}-${edge.to}`),
                  }"
                />
              </svg>
              <div
                v-for="cell in variant.cells"
                :key="cell.step.pid"
                class="absolute"
                :style="{ left: `${cellOrigin(cell.position).x}px`, top: `${cellOrigin(cell.position).y}px` }"
              >
                <PipelineGraphStepCard
                  :cell="cell"
                  :needs="block.needs"
                  :selected="selectedStepId === cell.step.pid"
                  :dimmed="dimmed(cell.step.pid)"
                  :now="now"
                  @select="(pid) => emit('select', pid)"
                  @hover="(pid) => emit('hover', pid)"
                />
              </div>
            </div>
          </div>
          <ul v-if="layout !== 'list'" class="flex flex-col gap-0.5 text-xs" data-testid="graph-skip-reasons">
            <li v-for="note in skipNotes(variant)" :key="note" class="wrap-anywhere text-muted-foreground">
              {{ note }}
            </li>
          </ul>
        </div>
      </template>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import PipelineGraphApprovalControls from './PipelineGraphApprovalControls.vue';
import PipelineGraphStateIcon from './PipelineGraphStateIcon.vue';
import PipelineGraphStepCard from './PipelineGraphStepCard.vue';
import PipelineGraphStepList from './PipelineGraphStepList.vue';
import { useGraphStepText } from './useGraphStepText';
import Icon from '~/components/atomic/Icon.vue';
import { cellOrigin, variantSize } from '~/lib/pipeline-graph-layout';
import type { GraphBlock, GraphCell, GraphVariant } from '~/lib/pipeline-graph-model';
import type { PipelineWorkflow } from '~/lib/api/types';
import { matrixValueColor } from '~/lib/pipeline-utils';

const props = defineProps<{
  block: GraphBlock;
  collapsed: boolean;
  selectedStepId: number | null;
  dimmed: (pid: number) => boolean;
  // Keys are "from-to" step pids.
  highlightedEdges: Set<string>;
  // Fades the edges that are not highlighted, while a spotlight, filter or hover is active.
  edgesDimmed?: boolean;
  // Unix seconds.
  now: number;
  // Lets authorized users approve or decline a workflow waiting at an approval gate.
  approval?: { repoId: number; pipelineNumber: number; canApprove: (workflowId: number) => boolean } | null;
  // Phones read the steps top to bottom instead of following a graph sideways.
  layout?: 'graph' | 'list';
}>();

const emit = defineEmits<{
  toggle: [];
  select: [pid: number];
  hover: [pid: number | null];
  approvalUpdated: [];
}>();

const { t } = useI18n();
const { skipReasonText, skipNoteText } = useGraphStepText();

// The reasons steps did not run, each once, as a sentence naming the steps it applies to.
function skipNotes(variant: GraphVariant): string[] {
  const groups = new Map<string, { cell: GraphCell; steps: string[] }>();
  for (const cell of variant.cells) {
    const key = cell.state === 'skipped' ? skipReasonText(cell, props.block.needs) : '';
    if (key) {
      const group = groups.get(key) ?? { cell, steps: [] };
      group.steps.push(cell.step.name);
      groups.set(key, group);
    }
  }
  return [...groups.values()].map(({ cell, steps }) => skipNoteText(cell, steps, props.block.needs));
}

function isPendingGate(workflow: PipelineWorkflow): boolean {
  return workflow.approval_state === 'pending';
}

// The gate of a plain workflow, shown next to the block header.
const headerGate = computed(() => {
  const workflow = props.block.variants[0]?.workflow;
  return workflow && isPendingGate(workflow) ? workflow : undefined;
});

const nonEmptyVariants = computed(() => props.block.variants.filter((variant) => variant.cells.length > 0));
</script>

<style scoped>
.graph-edge {
  stroke: color-mix(in srgb, var(--muted-foreground) 35%, transparent);
  stroke-width: 1.5px;
}

.graph-edge.edge-running {
  stroke: var(--graph-running);
  stroke-dasharray: 5 4;
  animation: graph-edge-flow 0.8s linear infinite;
}

.graph-edge.edge-failure {
  stroke: var(--graph-failed);
  stroke-dasharray: 5 4;
}

.graph-edge.edge-highlight {
  stroke: var(--foreground);
  stroke-width: 2px;
}

.graph-edge.edge-dimmed {
  opacity: 0.15;
}

@keyframes graph-edge-flow {
  to {
    stroke-dashoffset: -9;
  }
}

@media (prefers-reduced-motion: reduce) {
  .graph-edge.edge-running {
    animation: none;
  }
}
</style>
