import { debounce } from 'lodash';
import { computed, ref } from 'vue';

import useApiClient from '~/compositions/useApiClient';
import type { StuckPipeline } from '~/lib/api/types';

const DISMISSED_KEY = 'crow-stuck-pipelines-dismissed';

function key(repoId: number, pipelineNumber: number): string {
  return `${repoId}-${pipelineNumber}`;
}

function loadDismissed(): string[] {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(DISMISSED_KEY) ?? '[]');
    return Array.isArray(parsed) ? parsed.filter((k): k is string => typeof k === 'string') : [];
  } catch {
    return [];
  }
}

// Module-scoped so every bell instance shares one list.
const stuck = ref<StuckPipeline[]>([]);
const dismissed = ref<Set<string>>(new Set(loadDismissed()));

function setDismissed(keys: Set<string>) {
  dismissed.value = keys;
  try {
    localStorage.setItem(DISMISSED_KEY, JSON.stringify([...keys]));
  } catch {
    // Storage can be unavailable; the dismissal then lasts for this page load only.
  }
}

// Stuck pipelines the user has not dismissed.
const visible = computed(() => stuck.value.filter((p) => !dismissed.value.has(key(p.repo_id, p.pipeline_number))));

async function load(): Promise<void> {
  stuck.value = await useApiClient().getUserStuckPipelines({ silent: true });
  // Forget dismissals of pipelines that are no longer stuck.
  const current = new Set(stuck.value.map((p) => key(p.repo_id, p.pipeline_number)));
  const kept = new Set([...dismissed.value].filter((k) => current.has(k)));
  if (kept.size !== dismissed.value.size) setDismissed(kept);
}

// Whether the pipeline is listed as stuck, so only its own events refetch.
function isStuck(repoId: number, pipelineNumber: number): boolean {
  return stuck.value.some((p) => p.repo_id === repoId && p.pipeline_number === pipelineNumber);
}

function dismiss(...items: StuckPipeline[]) {
  setDismissed(new Set([...dismissed.value, ...items.map((p) => key(p.repo_id, p.pipeline_number))]));
}

function dismissAll() {
  dismiss(...stuck.value);
}

export function useStuckPipelines() {
  return { stuck, visible, load, isStuck, dismiss, dismissAll };
}

export const refreshStuckPipelinesDebounced = debounce(() => {
  void load().catch(console.error);
}, 1000);
