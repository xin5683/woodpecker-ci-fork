import type { QueuePlacement, Task } from '~/lib/api/types';

export type QueueTaskStatus = 'running' | 'pending' | 'waiting_on_deps';

export interface QueueTask extends Task {
  status: QueueTaskStatus;
}

export type QueueCauseKind = 'no_agent' | 'agents_offline' | 'agents_disabled' | 'blocked' | 'waited_too_long';

// One reason tasks cannot make progress, and how many tasks it holds back.
export interface QueueCause {
  key: string;
  kind: QueueCauseKind;
  labels: string[];
  agents: string[];
  moreAgents: number;
  count: number;
  taskIds: Set<string>;
}

export function formatLabels(labels: Record<string, string>): string[] {
  return Object.entries(labels)
    .map(([key, value]) => `${key}=${value}`)
    .toSorted((a, b) => a.localeCompare(b));
}

function placementCause(placement: QueuePlacement) {
  if (placement.reason === 'no_agent') {
    const labels = formatLabels(placement.missing_labels ?? {});
    return { key: `no_agent:${labels.join(',')}`, kind: 'no_agent' as const, labels };
  }
  if (placement.reason === 'agents_offline' || placement.reason === 'agents_disabled') {
    return { key: `${placement.reason}:${(placement.agents ?? []).join(',')}`, kind: placement.reason };
  }
  return undefined;
}

function causeOf(task: QueueTask) {
  if (task.status === 'pending' && task.placement) {
    const cause = placementCause(task.placement);
    if (cause) return { labels: [], ...cause };
  }
  if (task.stuck_reason) {
    return { key: task.stuck_reason, kind: task.stuck_reason, labels: [] };
  }
  return undefined;
}

// Whether something holds the task back that waiting alone will not fix.
export function hasQueueCause(task: QueueTask): boolean {
  return causeOf(task) !== undefined;
}

// Groups the queued tasks by what holds them back, the largest group first, so that a
// missing label shows up once instead of once per task.
export function queueCauses(tasks: QueueTask[]): QueueCause[] {
  const causes = new Map<string, QueueCause>();
  for (const task of tasks) {
    const found = causeOf(task);
    if (!found) continue;
    const cause: QueueCause = causes.get(found.key) ?? {
      ...found,
      agents: task.placement?.agents ?? [],
      moreAgents: Math.max(0, (task.placement?.agent_count ?? 0) - (task.placement?.agents?.length ?? 0)),
      count: 0,
      taskIds: new Set(),
    };
    cause.count += 1;
    cause.taskIds.add(task.id);
    causes.set(found.key, cause);
  }
  return [...causes.values()].toSorted((a, b) => b.count - a.count || a.key.localeCompare(b.key));
}

export function matchesQueueSearch(task: QueueTask, query: string): boolean {
  const needle = query.toLowerCase();
  return (
    task.name.toLowerCase().includes(needle) ||
    task.agent_name?.toLowerCase().includes(needle) ||
    Object.entries(task.labels).some(
      ([key, value]) => value.toLowerCase().includes(needle) || `${key}=${value}`.toLowerCase().includes(needle),
    )
  );
}

export type QueueSort = 'time' | 'name' | 'repo' | 'agent';

export function compareQueueTasks(sort: QueueSort, a: QueueTask, b: QueueTask): number {
  switch (sort) {
    case 'time':
      return a.pipeline_created - b.pipeline_created;
    case 'name':
      return a.name.localeCompare(b.name);
    case 'repo':
      return queueTaskRepo(a).localeCompare(queueTaskRepo(b));
    case 'agent':
      return (a.agent_name ?? '').localeCompare(b.agent_name ?? '');
  }
}

export function queueTaskRepo(task: Task): string {
  return task.labels['crowci/repo-full-name'] ?? '';
}

export function inBatches<T>(items: T[], size: number): T[][] {
  const batches: T[][] = [];
  for (let start = 0; start < items.length; start += size) {
    batches.push(items.slice(start, start + size));
  }
  return batches;
}
