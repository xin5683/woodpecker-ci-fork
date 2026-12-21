import type { PipelineStatus } from '~/lib/api/types';

// `warning` is a failed step that is allowed to fail (`failure: ignore`); the model
// assigns it, a pipeline status alone never maps to it.
export type GraphState = 'running' | 'failed' | 'warning' | 'waiting' | 'passed' | 'pending' | 'cancelled' | 'skipped';

export const GRAPH_STATE_ORDER: readonly GraphState[] = [
  'running',
  'failed',
  'warning',
  'waiting',
  'passed',
  'pending',
  'cancelled',
  'skipped',
];

const STATUS_TO_STATE: Record<PipelineStatus, GraphState> = {
  running: 'running',
  started: 'running',
  preparing: 'running',
  failure: 'failed',
  error: 'failed',
  blocked: 'waiting',
  success: 'passed',
  pending: 'pending',
  killed: 'cancelled',
  skipped: 'skipped',
  declined: 'skipped',
};

export function graphState(status: PipelineStatus): GraphState {
  return STATUS_TO_STATE[status] ?? 'pending';
}

export function countGraphStates(states: Iterable<GraphState>): { state: GraphState; count: number }[] {
  const counts = new Map<GraphState, number>();
  for (const state of states) {
    counts.set(state, (counts.get(state) ?? 0) + 1);
  }
  return GRAPH_STATE_ORDER.filter((state) => counts.has(state)).map((state) => ({
    state,
    count: counts.get(state) as number,
  }));
}
