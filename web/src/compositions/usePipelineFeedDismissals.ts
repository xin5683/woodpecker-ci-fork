import { ref } from 'vue';

const STORAGE_KEY = 'crow-pipeline-feed-dismissed';
// Failures leave "Needs attention" on their own after a day, so older
// dismissals no longer hide anything.
const RETENTION_MS = 24 * 60 * 60 * 1000;

function load(): Record<number, number> {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw === null || raw === '') return {};
    const parsed = JSON.parse(raw) as Record<string, number>;
    const cutoff = Date.now() - RETENTION_MS;
    return Object.fromEntries(Object.entries(parsed).filter(([, at]) => typeof at === 'number' && at > cutoff));
  } catch {
    return {};
  }
}

// Module-scoped so every caller shares one set of dismissals.
const dismissed = ref<Record<number, number>>(load());

function persist() {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(dismissed.value));
  } catch {
    // Storage can be unavailable (private window, blocked site data); the
    // dismissal then lasts for this page load only.
  }
}

export default () => {
  function isDismissed(pipelineId: number): boolean {
    return pipelineId in dismissed.value;
  }

  function dismiss(...pipelineIds: number[]) {
    const now = Date.now();
    dismissed.value = { ...dismissed.value, ...Object.fromEntries(pipelineIds.map((id) => [id, now])) };
    persist();
  }

  return { isDismissed, dismiss };
};

// Test helper: forget every dismissal.
export function resetPipelineFeedDismissals() {
  dismissed.value = {};
  persist();
}
