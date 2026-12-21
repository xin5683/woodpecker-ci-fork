<template>
  <div v-if="shown.length > 0" :class="NOTICE_CLASSES">
    <RouterLink
      v-if="shown.length === 1"
      :to="runRoute(shown[0])"
      :title="$t('list_rows.open_failing', { name: failingRunName(shown[0]) })"
      :class="PART_CLASSES"
      class="pl-2.5"
    >
      <Icon name="alert" class="size-3.5 shrink-0" />
      <span class="max-w-40 truncate">{{ $t('list_rows.is_failing', { name: failingRunName(shown[0]) }) }}</span>
    </RouterLink>
    <DropdownMenu v-else :modal="false">
      <DropdownMenuTrigger :class="PART_CLASSES" class="pl-2.5">
        <Icon name="alert" class="size-3.5 shrink-0" />
        {{ $t('list_rows.failing_count', { count: shown.length }) }}
        <Icon name="chevron-down" class="size-3 shrink-0" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem v-for="run in shown" :key="run.id" as-child>
          <RouterLink :to="runRoute(run)">
            <PipelineStatusIcon :status="run.status" size="0.875rem" />
            <span class="max-w-56 truncate">{{ failingRunName(run) }}</span>
            <span class="ml-auto pl-3 text-muted-foreground tabular-nums">{{ `#${run.number}` }}</span>
          </RouterLink>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
    <button
      type="button"
      data-dismiss
      :title="$t('list_rows.dismiss_failing')"
      :aria-label="$t('list_rows.dismiss_failing')"
      :class="PART_CLASSES"
      class="border-l border-status-failure/30 px-1.5"
      @click="dismiss"
    >
      <Icon name="close" class="size-3 shrink-0" />
    </button>
  </div>
</template>

<script lang="ts" setup>
import { useStorage } from '@vueuse/core';
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';

import { failingRunName, findFailingRuns, loadDefaultBranchRuns, mergeRuns } from './failing-runs';
import PipelineStatusIcon from './PipelineStatusIcon.vue';

import Icon from '~/components/atomic/Icon.vue';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import useApiClient from '~/compositions/useApiClient';
import type { Pipeline, Repo } from '~/lib/api/types';

const props = defineProps<{
  repo: Repo;
  pipelines: Pipeline[];
  /** The list holds a filtered subset, which cannot say what is failing overall. */
  filtered: boolean;
}>();

// A status notice, not a filter: a tinted pill that links away instead of a toggle button.
const NOTICE_CLASSES =
  'hidden h-7 items-stretch overflow-hidden rounded-pill border border-status-failure/40 bg-[var(--tint-failure)] text-xs font-medium text-status-failure @min-[840px]/toolbar:inline-flex';
const PART_CLASSES =
  'inline-flex items-center gap-1.5 pr-2 transition-colors hover:underline underline-offset-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring';

const apiClient = useApiClient();
const history = ref<Pipeline[]>([]);

watch(
  [() => props.repo.id, () => props.repo.default_branch],
  async () => {
    history.value = [];
    const repoId = props.repo.id;
    const runs = await loadDefaultBranchRuns(apiClient, props.repo).catch(() => []);
    if (repoId === props.repo.id) history.value = runs;
  },
  { immediate: true },
);

const failing = computed(() =>
  props.filtered ? [] : findFailingRuns(mergeRuns(history.value, props.pipelines), props.repo.default_branch),
);

// Runs whose failure was dismissed, per repository. A new failing run brings the notice back.
const dismissed = useStorage<Record<string, number[]>>('crow:dismissed-failing-runs', {});

const shown = computed(() => {
  const hidden = dismissed.value[props.repo.id] ?? [];
  return failing.value.filter((run) => !hidden.includes(run.id));
});

function dismiss() {
  // Keep only runs that still fail, so the list does not grow forever.
  dismissed.value = { ...dismissed.value, [props.repo.id]: failing.value.map((run) => run.id) };
}

function runRoute(run: Pipeline) {
  return { name: 'repo-pipeline', params: { repoId: props.repo.id, pipelineId: run.number } };
}
</script>
