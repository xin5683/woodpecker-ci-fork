<template>
  <div class="flex flex-wrap items-center gap-x-1 md:gap-x-2">
    <button
      v-for="item in counts"
      :key="item.state"
      type="button"
      data-testid="graph-summary-chip"
      :data-state="item.state"
      class="group flex items-center rounded-pill focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary pointer-coarse:h-[44px]"
      :aria-pressed="spotlight === item.state"
      @click="emit('update:spotlight', spotlight === item.state ? null : item.state)"
    >
      <span
        class="flex min-h-6 items-center gap-1.5 rounded-pill border px-2.5 py-0.5 text-xs transition-colors group-hover:bg-accent/50"
        :class="spotlight === item.state ? 'border-foreground' : 'border-border'"
      >
        <PipelineGraphStateIcon :state="item.state" :size="12" />
        <span class="font-semibold">{{ item.count }}</span>
        <span class="text-muted-foreground max-md:sr-only">{{ labels[item.state] }}</span>
      </span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import PipelineGraphStateIcon from './PipelineGraphStateIcon.vue';
import type { GraphState } from '~/lib/pipeline-graph-state';

defineProps<{
  counts: { state: GraphState; count: number }[];
  spotlight: GraphState | null;
}>();

const emit = defineEmits<{
  'update:spotlight': [state: GraphState | null];
}>();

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
