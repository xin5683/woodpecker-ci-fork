<template>
  <RouterLink
    v-if="failing.length === 1"
    :to="runRoute(failing[0])"
    :title="$t('list_rows.open_failing', { name: failingRunName(failing[0]) })"
    :class="NOTICE_CLASSES"
  >
    <Icon name="alert" class="size-3.5 shrink-0" />
    <span class="max-w-40 truncate">{{ $t('list_rows.is_failing', { name: failingRunName(failing[0]) }) }}</span>
  </RouterLink>
  <DropdownMenu v-else-if="failing.length > 1" :modal="false">
    <DropdownMenuTrigger :class="NOTICE_CLASSES">
      <Icon name="alert" class="size-3.5 shrink-0" />
      {{ $t('list_rows.failing_count', { count: failing.length }) }}
      <Icon name="chevron-down" class="size-3 shrink-0" />
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end">
      <DropdownMenuItem v-for="run in failing" :key="run.id" as-child>
        <RouterLink :to="runRoute(run)">
          <PipelineStatusIcon :status="run.status" size="0.875rem" />
          <span class="max-w-56 truncate">{{ failingRunName(run) }}</span>
          <span class="ml-auto pl-3 text-muted-foreground tabular-nums">{{ `#${run.number}` }}</span>
        </RouterLink>
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>

<script lang="ts" setup>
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
  'hidden h-7 items-center gap-1.5 rounded-full border border-status-failure/40 bg-status-failure/10 px-2.5 text-xs font-medium text-status-failure transition-colors hover:bg-status-failure/20 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring @min-[840px]/toolbar:inline-flex';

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

function runRoute(run: Pipeline) {
  return { name: 'repo-pipeline', params: { repoId: props.repo.id, pipelineId: run.number } };
}
</script>
