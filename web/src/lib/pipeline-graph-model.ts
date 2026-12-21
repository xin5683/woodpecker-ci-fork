import type { PipelineStatus, PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import type { GraphState } from '~/lib/pipeline-graph-state';
import type { GridPosition } from '~/lib/pipeline-graph-layout';
import type { SkipReason } from '~/lib/step-skip-reason';
import { layoutSteps, routeEdges } from '~/lib/pipeline-graph-layout';
import { graphState } from '~/lib/pipeline-graph-state';
import {
  classifyMatrixAxes,
  duplicateEntryAxis,
  getLatestAttempts,
  identifyMatrixGroupsMap,
} from '~/lib/pipeline-utils';
import { isFailingStep, stepSkipReasons } from '~/lib/step-skip-reason';

export type EdgeKind = 'normal' | 'running' | 'failure';

export interface GraphCell {
  step: PipelineStep;
  state: GraphState;
  position: GridPosition;
  skipReason?: SkipReason;
  // The step waits because its workflow waits at an approval gate.
  awaitingApproval: boolean;
}

// Step pids.
export interface GraphEdge {
  from: number;
  to: number;
  kind: EdgeKind;
}

export interface GraphVariant {
  workflow: PipelineWorkflow;
  label: { key: string; value: string }[];
  cells: GraphCell[];
  edges: GraphEdge[];
  // The path of each edge, by `edgeKey`, and the lanes they take below the cards.
  edgePaths: Map<string, string>;
  lanes: number;
  columns: number;
  rows: number;
}

export interface GraphNeed {
  name: string;
  state: GraphState;
}

export interface GraphBlock {
  // Matrix group key or workflow name.
  key: string;
  name: string;
  // Aggregated over the variants.
  state: GraphState;
  isMatrix: boolean;
  variants: GraphVariant[];
  needs: GraphNeed[];
  // Steps with a finished timestamp.
  done: number;
  total: number;
  // Steps whose graph state is 'failed'.
  failed: number;
}

// Higher wins when the workflows of a matrix are summarized in one state. A matrix waiting
// for approval stays waiting until every member passed, and a declined one never reads as passed.
const STATE_PRIORITY: Record<PipelineStatus, number> = {
  error: 9,
  failure: 8,
  killed: 7,
  running: 6,
  preparing: 6,
  started: 6,
  blocked: 5,
  pending: 4,
  declined: 3,
  success: 2,
  skipped: 1,
};

/** Summarizes the states of the workflows of a matrix, the most severe first. */
export function aggregateWorkflowState(workflows: PipelineWorkflow[]): PipelineStatus {
  let result: PipelineStatus = workflows[0]?.state ?? 'success';
  let highest = STATE_PRIORITY[result] ?? 0;
  for (const workflow of workflows.slice(1)) {
    const priority = STATE_PRIORITY[workflow.state] ?? 0;
    if (priority > highest) {
      highest = priority;
      result = workflow.state;
    }
  }
  return result;
}

/**
 * Connects each step to the steps it depends on. A dependency is only looked up
 * among the steps of the same workflow; a name that is not there gets no edge.
 * The edges a failure travelled along to skip its dependents are 'failure'.
 */
function stepEdges(workflow: PipelineWorkflow, skipReasons: Map<number, SkipReason>): GraphEdge[] {
  const edges: GraphEdge[] = [];
  const steps = workflow.children ?? [];
  const stepsByName = new Map(steps.map((step) => [step.name, step]));
  const skippedByFailure = (step: PipelineStep) => skipReasons.get(step.pid)?.kind === 'dependency_failed';

  for (const step of steps) {
    for (const dependency of new Set(step.depends_on ?? [])) {
      const source = stepsByName.get(dependency);
      if (!source) {
        continue;
      }
      const failurePath = skippedByFailure(step) && (isFailingStep(source) || skippedByFailure(source));
      let kind: EdgeKind = 'normal';
      if (failurePath) {
        kind = 'failure';
      } else if (graphState(step.state) === 'running') {
        kind = 'running';
      }
      edges.push({ from: source.pid, to: step.pid, kind });
    }
  }
  return edges;
}

// A failed step that is allowed to fail does not fail its workflow, so it is shown as a
// warning rather than a failure.
function cellState(step: PipelineStep): GraphState {
  const state = graphState(step.state);
  return state === 'failed' && step.failure === 'ignore' ? 'warning' : state;
}

function buildVariant(
  workflow: PipelineWorkflow,
  pipelineStatus: PipelineStatus,
  label: GraphVariant['label'],
): GraphVariant {
  const steps = workflow.children ?? [];
  const skipReasons = stepSkipReasons(workflow, pipelineStatus);
  const positions = layoutSteps(
    steps.map((step) => ({ id: step.pid, name: step.name, dependsOn: step.depends_on ?? [] })),
  );
  const cells: GraphCell[] = steps.map((step) => ({
    step,
    state: cellState(step),
    position: positions.get(step.pid) ?? { column: 0, row: 0 },
    skipReason: skipReasons.get(step.pid),
    awaitingApproval: workflow.state === 'blocked' && step.state === 'pending',
  }));
  const edges = stepEdges(workflow, skipReasons);
  const { paths, lanes } = routeEdges(new Map(cells.map((cell) => [cell.step.pid, cell.position])), edges);
  return {
    workflow,
    label,
    cells,
    edges,
    edgePaths: paths,
    lanes,
    columns: cells.length === 0 ? 0 : Math.max(...cells.map((c) => c.position.column)) + 1,
    rows: cells.length === 0 ? 0 : Math.max(...cells.map((c) => c.position.row)) + 1,
  };
}

export function buildGraphBlocks(workflows: PipelineWorkflow[], pipelineStatus: PipelineStatus): GraphBlock[] {
  const groups = identifyMatrixGroupsMap(getLatestAttempts(workflows));
  const groupKeyOfWorkflow = new Map<string, string>();
  const groupStates = new Map<string, GraphState>();
  for (const [key, members] of groups) {
    groupStates.set(key, graphState(aggregateWorkflowState(members)));
    for (const member of members) {
      groupKeyOfWorkflow.set(member.name, key);
    }
  }

  const blocks: GraphBlock[] = [];
  for (const [key, members] of groups) {
    const isMatrix = members.length > 1;
    const axes = isMatrix ? classifyMatrixAxes(members) : undefined;
    const labelKeys = axes
      ? [...(axes.primary === undefined ? [] : [axes.primary]), ...axes.secondary, ...axes.partial]
      : [];
    const uniqueLabelKeys = [...new Set(labelKeys)];

    const variants = members.map((member) => {
      const entry = duplicateEntryAxis(member, members);
      return buildVariant(member, pipelineStatus, [
        ...(entry ? [entry] : []),
        ...uniqueLabelKeys
          .filter((k) => member.environ?.[k] !== undefined)
          .map((k) => ({ key: k, value: member.environ![k] })),
      ]);
    });

    const needNames = new Set<string>();
    for (const member of members) {
      for (const dependency of member.depends_on ?? []) {
        const target = groupKeyOfWorkflow.get(dependency) ?? dependency;
        if (target !== key && groupStates.has(target)) {
          needNames.add(dependency);
        }
      }
    }
    const needs: GraphNeed[] = [...needNames].map((name) => ({
      name,
      state: groupStates.get(groupKeyOfWorkflow.get(name) ?? name)!,
    }));

    const cells = variants.flatMap((variant) => variant.cells);
    blocks.push({
      key,
      name: key,
      state: groupStates.get(key)!,
      isMatrix,
      variants,
      needs,
      done: cells.filter((cell) => cell.step.finished !== undefined && cell.step.finished > 0).length,
      total: cells.length,
      failed: cells.filter((cell) => cell.state === 'failed').length,
    });
  }
  return orderByNeeds(blocks, groupKeyOfWorkflow);
}

/**
 * Orders blocks so that a block comes after the blocks it needs, keeping the original
 * order otherwise: each round takes the first remaining block whose needs are placed.
 * A dependency cycle cannot be satisfied, so its first remaining block is taken as is.
 */
function orderByNeeds(blocks: GraphBlock[], groupKeyOfWorkflow: Map<string, string>): GraphBlock[] {
  const remaining = [...blocks];
  const placed = new Set<string>();
  const ordered: GraphBlock[] = [];
  const ready = (block: GraphBlock) =>
    block.needs.every((need) => placed.has(groupKeyOfWorkflow.get(need.name) ?? need.name));
  while (remaining.length > 0) {
    const index = Math.max(0, remaining.findIndex(ready));
    const [block] = remaining.splice(index, 1);
    placed.add(block.key);
    ordered.push(block);
  }
  return ordered;
}

/** Keys of the blocks that are safe to fold: the ones that passed. */
export function defaultCollapsedBlocks(blocks: GraphBlock[]): Set<string> {
  return new Set(blocks.filter((block) => block.state === 'passed').map((block) => block.key));
}

/** The step with its direct upstream and downstream steps. */
export function connectedSteps(block: GraphBlock, pid: number): Set<number> {
  const result = new Set<number>([pid]);
  const variant = block.variants.find((v) => v.cells.some((cell) => cell.step.pid === pid));
  for (const edge of variant?.edges ?? []) {
    if (edge.from === pid) result.add(edge.to);
    if (edge.to === pid) result.add(edge.from);
  }
  return result;
}
