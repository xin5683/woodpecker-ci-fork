<template>
  <div ref="root" class="flex h-full min-h-0 flex-col gap-3 overflow-y-auto p-3 md:p-4">
    <PipelineGraphToolbar
      v-if="!isPhone"
      v-model:query="query"
      v-model:workflow="workflow"
      v-model:graph-on-phone="graphOnPhone"
      :blocks="blocks"
      :is-phone="isPhone"
      :popout="popout"
      @collapse-all="collapseAll"
      @expand-all="expandAll"
      @pop-out="emit('popOut')"
    />

    <div class="flex flex-wrap items-center gap-x-2 gap-y-1 md:gap-y-2">
      <PipelineGraphSummary v-model:spotlight="spotlight" :counts="counts" />
      <Button
        v-if="firstFailedPid !== null"
        :variant="isPhone ? 'ghost' : 'outline'"
        size="sm"
        data-testid="graph-jump-failed"
        class="px-2 md:ml-auto md:px-3 pointer-coarse:h-[44px]"
        :aria-label="t('repo.pipeline.graph.jump_to_failed')"
        @click="jumpToFailed"
      >
        <Icon name="status-failure" class="text-destructive" />
        {{ isPhone ? t('repo.pipeline.graph.failed_step') : t('repo.pipeline.graph.jump_to_failed') }}
      </Button>
      <button
        v-if="isPhone"
        type="button"
        data-testid="graph-tools-toggle"
        class="relative ml-auto inline-flex size-10 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-accent/50 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary pointer-coarse:size-[44px]"
        :class="{ 'bg-accent text-foreground': toolsOpen }"
        :title="t('repo.pipeline.graph.tools')"
        :aria-label="t('repo.pipeline.graph.tools')"
        :aria-expanded="toolsOpen"
        aria-controls="graph-tools"
        @click="toolsOpen = !toolsOpen"
      >
        <Icon name="filter" class="h-4 w-4" />
        <span
          v-if="isFiltered"
          class="absolute right-2 top-2 size-2 rounded-full bg-primary"
          data-testid="graph-tools-active"
        />
      </button>
    </div>

    <div v-if="isPhone" id="graph-tools">
      <PipelineGraphToolbar
        v-if="toolsOpen"
        v-model:query="query"
        v-model:workflow="workflow"
        v-model:graph-on-phone="graphOnPhone"
        :blocks="blocks"
        :is-phone="isPhone"
        :popout="popout"
        @collapse-all="collapseAll"
        @expand-all="expandAll"
        @pop-out="emit('popOut')"
      />
    </div>

    <p v-if="isCutOff" class="text-xs text-muted-foreground" data-testid="graph-scroll-hint">
      {{ t('repo.pipeline.graph.scroll_hint') }}
    </p>

    <div class="flex flex-col gap-4">
      <PipelineGraphBlock
        v-for="block in blocks"
        :key="block.key"
        :block="block"
        :collapsed="collapsed.has(block.key)"
        :selected-step-id="selectedStepId"
        :dimmed="dimmed"
        :highlighted-edges="highlightedEdges"
        :edges-dimmed="edgesDimmed"
        :now="nowSeconds"
        :approval="approval"
        :layout="layout"
        @approval-updated="onApprovalUpdated"
        @toggle="onToggle(block.key)"
        @select="(pid) => emit('selectStep', pid)"
        @hover="(pid) => (hovered = pid)"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { useElementSize, useIntervalFn, useMediaQuery, useNow } from '@vueuse/core';
import { computed, nextTick, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import PipelineGraphBlock from './PipelineGraphBlock.vue';
import PipelineGraphSummary from './PipelineGraphSummary.vue';
import PipelineGraphToolbar from './PipelineGraphToolbar.vue';
import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import useApiClient from '~/compositions/useApiClient';
import type { Pipeline } from '~/lib/api/types';
import { variantSize } from '~/lib/pipeline-graph-layout';
import type { GraphFilter } from '~/lib/pipeline-graph-filter';
import { matchGraph } from '~/lib/pipeline-graph-filter';
import { buildGraphBlocks, connectedSteps, defaultCollapsedBlocks } from '~/lib/pipeline-graph-model';
import type { GraphState } from '~/lib/pipeline-graph-state';
import { countGraphStates } from '~/lib/pipeline-graph-state';
import { usePipelineStore } from '~/store/pipelines';

const props = defineProps<{
  pipeline: Pipeline;
  selectedStepId: number | null;
  popout?: boolean;
  // Enables approving and declining approval gates from the graph.
  repoId?: number;
}>();

const emit = defineEmits<{
  selectStep: [pid: number];
  popOut: [];
}>();

const FAILURE_CONTEXT_PX = 64;

const { t } = useI18n();

const blocks = computed(() => buildGraphBlocks(props.pipeline.workflows ?? [], props.pipeline.status));

const counts = computed(() =>
  countGraphStates(blocks.value.flatMap((block) => block.variants.flatMap((v) => v.cells.map((c) => c.state)))),
);

const root = ref<HTMLElement>();

const firstFailedPid = computed(() => {
  const cells = blocks.value.flatMap((block) => block.variants.flatMap((variant) => variant.cells));
  return cells.find((cell) => cell.state === 'failed')?.step.pid ?? null;
});

// Collapsed block keys. Owned here: live prop updates never touch it.
const collapsed = ref(new Set<string>());
const collapseInitialised = ref(false);

watch(
  [blocks, collapseInitialised],
  () => {
    if (!collapseInitialised.value && blocks.value.length > 0) {
      collapsed.value = defaultCollapsedBlocks(blocks.value);
      collapseInitialised.value = true;
      void settle();
    }
  },
  { immediate: true },
);

const isPhone = useMediaQuery('(max-width: 767px)');
const graphOnPhone = ref(false);
const toolsOpen = ref(false);
const layout = computed(() => (isPhone.value && !graphOnPhone.value ? 'list' : 'graph'));

const { width: viewWidth } = useElementSize(root);
const isCutOff = computed(
  () =>
    layout.value === 'graph' &&
    viewWidth.value > 0 &&
    blocks.value.some((block) =>
      block.variants.some((variant) => variantSize(variant.columns, variant.rows).width > viewWidth.value),
    ),
);

// A folded workflow hides what the user opened the graph to see, so one stays folded only
// when opening it would make the view scroll. This runs before the browser paints.
async function unfoldWhatFits() {
  await nextTick();
  const view = root.value;
  if (!view || view.clientHeight === 0) return;

  for (const key of collapsed.value) {
    if (view.scrollHeight > view.clientHeight) return;
    collapsed.value = new Set([...collapsed.value].filter((other) => other !== key));
    await nextTick();
    if (view.scrollHeight > view.clientHeight) {
      collapsed.value = new Set([...collapsed.value, key]);
      await nextTick();
    }
  }
}

async function settle() {
  await unfoldWhatFits();
  if (props.selectedStepId !== null) {
    reveal(props.selectedStepId);
  } else if (firstFailedPid.value !== null) {
    await nextTick();
    centerInLane(firstFailedPid.value);
    bringIntoView(firstFailedPid.value);
  }
}

// On a narrow screen the lane scrolls sideways, and a failure could start out of sight.
function centerInLane(pid: number | null) {
  const card = root.value?.querySelector<HTMLElement>(`[data-pid="${pid}"]`);
  const lane = card?.closest<HTMLElement>('[data-graph-scroll]');
  if (!card || !lane) return;
  const cardBox = card.getBoundingClientRect();
  const laneBox = lane.getBoundingClientRect();
  lane.scrollLeft += cardBox.left - laneBox.left - (laneBox.width - cardBox.width) / 2;
}

// The workflows above a failure can be long enough to push it past the end of the view.
function bringIntoView(pid: number | null) {
  const view = root.value;
  const card = view?.querySelector<HTMLElement>(`[data-pid="${pid}"]`);
  if (!view || !card) return;
  const viewBox = view.getBoundingClientRect();
  const cardBox = card.getBoundingClientRect();
  if (cardBox.bottom > viewBox.bottom) {
    view.scrollTop += cardBox.top - viewBox.top - FAILURE_CONTEXT_PX;
  }
}

function jumpToFailed() {
  if (firstFailedPid.value !== null) emit('selectStep', firstFailedPid.value);
}

// Expands the block of a step and scrolls its card into view, e.g. after "Show in graph".
function reveal(pid: number) {
  const block = blocks.value.find((b) => b.variants.some((v) => v.cells.some((c) => c.step.pid === pid)));
  if (!block) return;
  if (collapsed.value.has(block.key)) {
    collapsed.value = new Set([...collapsed.value].filter((key) => key !== block.key));
  }
  void nextTick(() => {
    root.value
      ?.querySelector(`[data-pid="${pid}"]`)
      ?.scrollIntoView({ behavior: 'smooth', block: 'center', inline: 'center' });
  });
}

watch(
  () => props.selectedStepId,
  (pid) => {
    if (pid !== null && collapseInitialised.value) reveal(pid);
  },
);

function toggle(key: string) {
  const next = new Set(collapsed.value);
  if (!next.delete(key)) next.add(key);
  collapsed.value = next;
}

const query = ref('');
const workflow = ref<GraphFilter['workflow']>('all');
const spotlight = ref<GraphState | null>(null);

const trimmedQuery = computed(() => query.value.trim());
const isFiltered = computed(() => trimmedQuery.value !== '' || workflow.value !== 'all');

const match = computed(() =>
  matchGraph(blocks.value, { query: trimmedQuery.value, workflow: workflow.value, spotlight: spotlight.value }),
);

watch(trimmedQuery, () => {
  const current = match.value;
  if (!current) return;
  collapsed.value = new Set([...collapsed.value].filter((key) => !current.blocks.has(key)));
});

const hovered = ref<number | null>(null);

// A different pipeline starts from a clean view.
watch(
  () => props.pipeline.id,
  () => {
    collapseInitialised.value = false;
    query.value = '';
    workflow.value = 'all';
    spotlight.value = null;
    hovered.value = null;
    toolsOpen.value = false;
  },
);

// A spotlit state whose last step changed state has no chip left to clear it with.
watch(counts, (current) => {
  if (spotlight.value !== null && !current.some((item) => item.state === spotlight.value)) {
    spotlight.value = null;
  }
});

// A card unmounted by collapsing its block under the pointer never fires mouseleave.
function onToggle(key: string) {
  hovered.value = null;
  toggle(key);
}

function collapseAll() {
  hovered.value = null;
  collapsed.value = new Set(blocks.value.map((block) => block.key));
}

function expandAll() {
  collapsed.value = new Set();
}

const hoveredBlock = computed(() => {
  const pid = hovered.value;
  if (pid === null) return null;
  return blocks.value.find((block) => block.variants.some((v) => v.cells.some((c) => c.step.pid === pid))) ?? null;
});

const connected = computed(() =>
  hovered.value !== null && hoveredBlock.value ? connectedSteps(hoveredBlock.value, hovered.value) : null,
);

const highlightedEdges = computed(() => {
  const pid = hovered.value;
  const block = hoveredBlock.value;
  if (pid === null || !block) return new Set<string>();
  return new Set(
    block.variants.flatMap((v) =>
      v.edges.filter((e) => e.from === pid || e.to === pid).map((e) => `${e.from}-${e.to}`),
    ),
  );
});

const edgesDimmed = computed(() => connected.value !== null || match.value !== null);

function dimmed(pid: number): boolean {
  if (connected.value && !connected.value.has(pid)) return true;
  return match.value !== null && !match.value.steps.has(pid);
}

// Approval gates waiting for a decision, and the ones the signed-in user may decide.
const pendingGateIds = computed(() =>
  blocks.value
    .flatMap((block) => block.variants.map((variant) => variant.workflow))
    .filter((workflow) => workflow.approval_state === 'pending')
    .map((workflow) => workflow.id)
    .toSorted((a, b) => a - b),
);
const approvableGateIds = ref(new Set<number>());

watch(
  () => [props.repoId, pendingGateIds.value.join(',')],
  async () => {
    if (props.repoId === undefined || pendingGateIds.value.length === 0) {
      approvableGateIds.value = new Set();
      return;
    }
    try {
      const { approvals } = await useApiClient().getUserPendingApprovals({ silent: true });
      approvableGateIds.value = new Set((approvals ?? []).map((item) => item.workflow.id));
    } catch {
      // Anonymous viewers and failed lookups see the gate without the buttons enabled.
      approvableGateIds.value = new Set();
    }
  },
  { immediate: true },
);

const approval = computed(() =>
  props.repoId === undefined
    ? null
    : {
        repoId: props.repoId,
        pipelineNumber: props.pipeline.number,
        canApprove: (workflowId: number) => approvableGateIds.value.has(workflowId),
      },
);

async function onApprovalUpdated() {
  if (props.repoId === undefined) return;
  await usePipelineStore().loadPipeline(props.repoId, props.pipeline.number);
}

const now = useNow({ scheduler: (tick) => useIntervalFn(tick, 1000) });
const nowSeconds = computed(() => Math.floor(now.value.getTime() / 1000));
</script>
