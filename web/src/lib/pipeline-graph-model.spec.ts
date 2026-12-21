import type { PipelineStatus, PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import { describe, expect, it } from 'vitest';
import {
  aggregateWorkflowState,
  buildGraphBlocks,
  connectedSteps,
  defaultCollapsedBlocks,
} from '~/lib/pipeline-graph-model';

function step(
  pid: number,
  name: string,
  state: PipelineStatus = 'success',
  dependsOn: string[] = [],
  extra: Partial<PipelineStep> = {},
): PipelineStep {
  return {
    id: pid,
    uuid: `step-${pid}`,
    pipeline_id: 1,
    pid,
    ppid: 1,
    name,
    state,
    exit_code: 0,
    depends_on: dependsOn,
    original_step_id: 0,
    attempt: 1,
    ...extra,
  };
}

function workflow(
  pid: number,
  name: string,
  children: PipelineStep[],
  extra: Partial<PipelineWorkflow> = {},
): PipelineWorkflow {
  return {
    id: pid,
    pipeline_id: 1,
    pid,
    name,
    pipeline_name: name,
    state: 'success',
    original_workflow_id: 0,
    attempt: 1,
    children,
    ...extra,
  };
}

describe('buildGraphBlocks', () => {
  it('uses only the latest attempt of each workflow', () => {
    const blocks = buildGraphBlocks(
      [workflow(1, 'test', [step(11, 'old')], { attempt: 1 }), workflow(2, 'test', [step(21, 'new')], { attempt: 2 })],
      'success',
    );
    expect(blocks).toHaveLength(1);
    expect(blocks[0].variants[0].cells.map((c) => c.step.name)).toEqual(['new']);
  });

  it('groups matrix workflows into one block with variants labelled by the varying axes', () => {
    const blocks = buildGraphBlocks(
      [
        workflow(1, 'test-1', [step(11, 'unit')], { pipeline_name: 'test', environ: { GO: '1.25', OS: 'linux' } }),
        workflow(2, 'test-2', [step(21, 'unit')], { pipeline_name: 'test', environ: { GO: '1.26', OS: 'linux' } }),
      ],
      'success',
    );
    expect(blocks).toHaveLength(1);
    expect(blocks[0].key).toBe('test');
    expect(blocks[0].isMatrix).toBe(true);
    expect(blocks[0].variants.map((v) => v.label)).toEqual([
      [{ key: 'GO', value: '1.25' }],
      [{ key: 'GO', value: '1.26' }],
    ]);
  });

  it('gives a plain workflow one unlabelled variant', () => {
    const [block] = buildGraphBlocks([workflow(1, 'lint', [step(11, 'run')])], 'success');
    expect(block.isMatrix).toBe(false);
    expect(block.variants[0].label).toEqual([]);
    expect(block.variants[0].columns).toBe(1);
    expect(block.variants[0].rows).toBe(1);
  });

  it('lists workflow dependencies as needs with the state of the needed block', () => {
    const blocks = buildGraphBlocks(
      [
        workflow(1, 'lint', [step(11, 'run', 'failure')], { state: 'failure' }),
        workflow(2, 'build', [step(21, 'a')], { depends_on: ['lint', 'ghost'] }),
      ],
      'failure',
    );
    expect(blocks[1].needs).toEqual([{ name: 'lint', state: 'failed' }]);
  });

  it('uses the aggregated state for a need on a matrix group', () => {
    const blocks = buildGraphBlocks(
      [
        workflow(1, 'test-1', [step(11, 'a')], { pipeline_name: 'test', environ: { GO: '1' } }),
        workflow(2, 'test-2', [step(21, 'a', 'running')], {
          pipeline_name: 'test',
          environ: { GO: '2' },
          state: 'running',
        }),
        workflow(3, 'deploy', [step(31, 'a')], { depends_on: ['test'] }),
      ],
      'running',
    );
    expect(blocks[1].needs).toEqual([{ name: 'test', state: 'running' }]);
  });

  it('marks edges into running steps and along a failure', () => {
    const [block] = buildGraphBlocks(
      [
        workflow(
          1,
          'ci',
          [
            step(1, 'a'),
            step(2, 'b', 'running', ['a']),
            step(3, 'c', 'failure', ['a']),
            step(4, 'd', 'skipped', ['c']),
            step(5, 'e', 'skipped', ['d']),
          ],
          { state: 'failure' },
        ),
      ],
      'failure',
    );
    const kinds = Object.fromEntries(block.variants[0].edges.map((e) => [`${e.from}-${e.to}`, e.kind]));
    expect(kinds).toEqual({ '1-2': 'running', '1-3': 'normal', '3-4': 'failure', '4-5': 'failure' });
  });

  it('animates edges into started and preparing steps like running ones', () => {
    const [block] = buildGraphBlocks(
      [
        workflow(1, 'ci', [step(1, 'a'), step(2, 'b', 'started', ['a']), step(3, 'c', 'preparing', ['a'])], {
          state: 'running',
        }),
      ],
      'running',
    );
    const kinds = Object.fromEntries(block.variants[0].edges.map((e) => [`${e.from}-${e.to}`, e.kind]));
    expect(kinds).toEqual({ '1-2': 'running', '1-3': 'running' });
  });

  it('emits one edge for a dependency listed twice', () => {
    const [block] = buildGraphBlocks(
      [workflow(1, 'ci', [step(1, 'a'), step(2, 'b', 'success', ['a', 'a'])])],
      'success',
    );
    expect(block.variants[0].edges).toEqual([{ from: 1, to: 2, kind: 'normal' }]);
  });

  it('orders blocks so a workflow comes after the workflows it needs', () => {
    const blocks = buildGraphBlocks(
      [
        workflow(1, 'build', [step(11, 'a')]),
        workflow(2, 'deploy', [step(21, 'a')], { depends_on: ['test'] }),
        workflow(3, 'docs', [step(31, 'a')]),
        workflow(4, 'notify', [step(41, 'a')], { depends_on: ['deploy'] }),
        workflow(5, 'release', [step(51, 'a')], { depends_on: ['build'] }),
        workflow(6, 'test', [step(61, 'a')]),
      ],
      'running',
    );
    expect(blocks.map((b) => b.key)).toEqual(['build', 'docs', 'release', 'test', 'deploy', 'notify']);
  });

  it('keeps every block when workflow dependencies form a cycle', () => {
    const blocks = buildGraphBlocks(
      [
        workflow(1, 'a', [step(11, 'x')], { depends_on: ['b'] }),
        workflow(2, 'b', [step(21, 'x')], { depends_on: ['a'] }),
      ],
      'running',
    );
    expect(blocks.map((b) => b.key)).toEqual(['a', 'b']);
  });

  it('shows a failed step that may fail as a warning and does not count it as failed', () => {
    const [block] = buildGraphBlocks(
      [
        workflow(1, 'ci', [
          step(1, 'flaky', 'failure', [], { failure: 'ignore', finished: 10 }),
          step(2, 'real', 'failure', [], { finished: 11 }),
        ]),
      ],
      'failure',
    );
    expect(block.variants[0].cells.map((c) => c.state)).toEqual(['warning', 'failed']);
    expect(block.failed).toBe(1);
  });

  it('marks the steps of a workflow waiting at an approval gate', () => {
    const [block] = buildGraphBlocks(
      [workflow(1, 'deploy', [step(1, 'migrate', 'pending'), step(2, 'rollout', 'pending')], { state: 'blocked' })],
      'blocked',
    );
    expect(block.variants[0].cells.map((c) => c.awaitingApproval)).toEqual([true, true]);
  });

  it('counts done, total and failed steps', () => {
    const [block] = buildGraphBlocks(
      [
        workflow(1, 'ci', [
          step(1, 'a', 'success', [], { finished: 10 }),
          step(2, 'b', 'failure', [], { finished: 11 }),
          step(3, 'c', 'running'),
        ]),
      ],
      'running',
    );
    expect([block.done, block.total, block.failed]).toEqual([2, 3, 1]);
  });

  it('keeps a workflow without steps as a block with an empty variant', () => {
    const [block] = buildGraphBlocks([workflow(1, 'empty', [])], 'success');
    expect(block.variants).toHaveLength(1);
    expect(block.variants[0].cells).toEqual([]);
    expect([block.variants[0].columns, block.variants[0].rows]).toEqual([0, 0]);
  });
});

describe('buildGraphBlocks with identical matrix entries', () => {
  it('keeps both entries and labels them apart', () => {
    const environ = { VERSION: '1' };
    const blocks = buildGraphBlocks(
      [
        workflow(1, 'build', [step(2, 'clone')], { axis_id: 1, environ }),
        workflow(3, 'build', [step(4, 'clone', 'failure')], { axis_id: 2, environ, state: 'failure' }),
      ],
      'failure',
    );

    expect(blocks[0].isMatrix).toBe(true);
    expect(blocks[0].failed).toBe(1);
    expect(blocks[0].variants.map((v) => v.label)).toEqual([
      [{ key: 'entry', value: '1' }],
      [{ key: 'entry', value: '2' }],
    ]);
  });
});

describe('defaultCollapsedBlocks', () => {
  it('collapses only passed blocks', () => {
    const blocks = buildGraphBlocks(
      [
        workflow(1, 'ok', [step(11, 'a')]),
        workflow(2, 'bad', [step(21, 'a', 'failure')], { state: 'failure' }),
        workflow(3, 'live', [step(31, 'a', 'running')], { state: 'running' }),
      ],
      'running',
    );
    expect(defaultCollapsedBlocks(blocks)).toEqual(new Set(['ok']));
  });
});

describe('connectedSteps', () => {
  it('returns a step with its direct upstream and downstream steps', () => {
    const [block] = buildGraphBlocks(
      [
        workflow(1, 'ci', [
          step(1, 'clone'),
          step(2, 'restore-cache', 'success', ['clone']),
          step(3, 'dummy-web', 'success', ['clone']),
          step(4, 'vendor', 'success', ['restore-cache']),
          step(5, 'test', 'success', ['vendor', 'dummy-web']),
          step(6, 'sqlite', 'success', ['vendor']),
          step(7, 'save-cache', 'success', ['test']),
        ]),
      ],
      'success',
    );
    expect(connectedSteps(block, 4)).toEqual(new Set([4, 2, 5, 6]));
  });
});

describe('aggregateWorkflowState', () => {
  it('reports the most severe state of a matrix', () => {
    const states = (...values: PipelineStatus[]) =>
      aggregateWorkflowState(values.map((state, i) => workflow(i, `w${i}`, [], { state })));
    expect(states('success', 'running', 'skipped')).toBe('running');
    expect(states('success', 'failure', 'error')).toBe('error');
    expect(states('skipped')).toBe('skipped');
  });

  it('reports a matrix waiting for approval as blocked', () => {
    const states = (...values: PipelineStatus[]) =>
      aggregateWorkflowState(values.map((state, i) => workflow(i, `w${i}`, [], { state })));
    expect(states('blocked', 'blocked')).toBe('blocked');
    expect(states('blocked', 'success')).toBe('blocked');
    expect(states('success', 'blocked', 'pending')).toBe('blocked');
    expect(states('running', 'blocked')).toBe('running');
  });

  it('reports a declined matrix as declined, not passed', () => {
    const states = (...values: PipelineStatus[]) =>
      aggregateWorkflowState(values.map((state, i) => workflow(i, `w${i}`, [], { state })));
    expect(states('declined', 'declined')).toBe('declined');
    expect(states('declined', 'success')).toBe('declined');
    expect(states('skipped', 'declined')).toBe('declined');
  });
});
