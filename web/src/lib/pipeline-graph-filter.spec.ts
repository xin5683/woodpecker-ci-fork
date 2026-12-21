import type { PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import type { GraphBlock, GraphCell, GraphVariant } from '~/lib/pipeline-graph-model';
import type { GraphState } from '~/lib/pipeline-graph-state';
import { describe, expect, it } from 'vitest';
import { matchGraph } from '~/lib/pipeline-graph-filter';

function cell(pid: number, name: string, state: GraphState = 'passed'): GraphCell {
  return {
    step: { id: pid, pid, name, state: 'success' } as PipelineStep,
    state,
    position: { column: 0, row: 0 },
    awaitingApproval: false,
  };
}

function variant(
  pid: number,
  name: string,
  cells: GraphCell[],
  environ: Record<string, string> = {},
  label: { key: string; value: string }[] = [],
): GraphVariant {
  return {
    workflow: { id: pid, pid, name, environ } as PipelineWorkflow,
    label,
    cells,
    edges: [],
    edgePaths: new Map(),
    lanes: 0,
    columns: 1,
    rows: cells.length,
  };
}

function block(key: string, variants: GraphVariant[], name = key): GraphBlock {
  return {
    key,
    name,
    state: 'passed',
    isMatrix: variants.length > 1,
    variants,
    needs: [],
    done: 0,
    total: 0,
    failed: 0,
  };
}

const blocks: GraphBlock[] = [
  block('lint', [variant(1, 'lint', [cell(11, 'golangci'), cell(12, 'eslint', 'running')])]),
  block('test', [
    variant(2, 'test-1', [cell(21, 'sqlite'), cell(22, 'postgres')], { GO: '1.25' }, [{ key: 'GO', value: '1.25' }]),
    variant(3, 'test-2', [cell(31, 'sqlite', 'running')], { GO: '1.26' }, [{ key: 'GO', value: '1.26' }]),
  ]),
];

const none = { query: '', workflow: 'all', spotlight: null } as const;

describe('matchGraph', () => {
  it('returns null when no filter is active', () => {
    expect(matchGraph(blocks, none)).toBeNull();
  });

  it('matches step names case-insensitively and reports the block', () => {
    const match = matchGraph(blocks, { ...none, query: 'SQLI' });
    expect([...match!.steps].toSorted()).toEqual([21, 31]);
    expect([...match!.blocks]).toEqual(['test']);
  });

  it('matches every step of a block by its name', () => {
    const match = matchGraph(blocks, { ...none, query: 'lint' });
    expect([...match!.steps].toSorted()).toEqual([11, 12]);
    expect([...match!.blocks]).toEqual(['lint']);
  });

  it('matches every step of a variant by its label', () => {
    const match = matchGraph(blocks, { ...none, query: 'go=1.25' });
    expect([...match!.steps].toSorted()).toEqual([21, 22]);
  });

  it('matches every step of a variant by its workflow name', () => {
    const match = matchGraph(blocks, { ...none, query: 'test-2' });
    expect([...match!.steps]).toEqual([31]);
  });

  it('returns an empty match when nothing fits', () => {
    const match = matchGraph(blocks, { ...none, query: 'nope' });
    expect(match!.steps.size).toBe(0);
    expect(match!.blocks.size).toBe(0);
  });

  it('restricts to the block of the workflow filter', () => {
    const match = matchGraph(blocks, { ...none, workflow: 'lint' });
    expect([...match!.steps].toSorted()).toEqual([11, 12]);
  });

  it('matches only steps in the spotlight state', () => {
    const match = matchGraph(blocks, { ...none, spotlight: 'running' });
    expect([...match!.steps].toSorted()).toEqual([12, 31]);
  });

  it('requires the query and the spotlight to both hold', () => {
    const match = matchGraph(blocks, { ...none, query: 'sqlite', spotlight: 'running' });
    expect([...match!.steps]).toEqual([31]);
  });
});
