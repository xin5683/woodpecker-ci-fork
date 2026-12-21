import { describe, expect, it } from 'vitest';
import type { Pipeline, PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import { findFirstFailedStep, findFirstRunningStep } from './failed-step';

function step(pid: number, state: PipelineStep['state'], failure = 'fail'): PipelineStep {
  return { id: pid, pid, name: `step-${pid}`, state, failure } as PipelineStep;
}

function workflow(pid: number, children: PipelineStep[], attempt = 1, original = 0): PipelineWorkflow {
  return {
    id: pid,
    pid,
    name: 'ci',
    pipeline_name: 'ci',
    state: 'failure',
    attempt,
    original_workflow_id: original,
    children,
  } as PipelineWorkflow;
}

function pipeline(status: Pipeline['status'], workflows: PipelineWorkflow[]): Pipeline {
  return { status, workflows } as Pipeline;
}

describe('findFirstFailedStep', () => {
  it('returns the first failing step of a failed pipeline', () => {
    const failed = step(3, 'failure');
    const flow = workflow(1, [step(2, 'success'), failed, step(4, 'skipped')]);
    expect(findFirstFailedStep(pipeline('failure', [flow]))).toBe(failed);
  });

  it('walks steps in pid order whatever order they arrive in', () => {
    const first = step(2, 'failure');
    const flow = workflow(1, [step(3, 'failure'), first]);
    expect(findFirstFailedStep(pipeline('failure', [flow]))).toBe(first);
  });

  it('passes over a step that is allowed to fail', () => {
    const failed = step(3, 'failure');
    const flow = workflow(1, [step(2, 'failure', 'ignore'), failed]);
    expect(findFirstFailedStep(pipeline('failure', [flow]))).toBe(failed);
  });

  it('reads the latest attempt of a rerun workflow', () => {
    const rerun = step(11, 'error');
    const original = workflow(1, [step(2, 'failure')]);
    const attempt = workflow(10, [rerun], 2, 1);
    expect(findFirstFailedStep(pipeline('failure', [original, attempt]))).toBe(rerun);
  });

  it('returns nothing for a pipeline that did not fail', () => {
    const flow = workflow(1, [step(2, 'failure', 'ignore')]);
    expect(findFirstFailedStep(pipeline('success', [flow]))).toBeUndefined();
    expect(findFirstFailedStep(pipeline('running', [flow]))).toBeUndefined();
    expect(findFirstFailedStep(undefined)).toBeUndefined();
  });

  it('returns nothing when a failed pipeline has no failing step', () => {
    expect(findFirstFailedStep(pipeline('error', []))).toBeUndefined();
  });
});

describe('findFirstRunningStep', () => {
  const step = (pid: number, state: string, type?: string) => ({ id: pid, pid, name: `s${pid}`, state, type });
  const live = (children: ReturnType<typeof step>[], status = 'running') =>
    ({
      status,
      workflows: [{ id: 1, pid: 1, name: 'w', pipeline_name: 'w', attempt: 1, original_workflow_id: 0, children }],
    }) as unknown as Pipeline;

  it('picks the running step over the finished ones before it', () => {
    expect(findFirstRunningStep(live([step(1, 'success'), step(2, 'running')]))?.pid).toBe(2);
  });

  it('counts a step that is still preparing', () => {
    expect(findFirstRunningStep(live([step(1, 'preparing')]))?.pid).toBe(1);
  });

  it('passes over a service, which runs beside the steps', () => {
    expect(findFirstRunningStep(live([step(1, 'running', 'service'), step(2, 'running')]))?.pid).toBe(2);
  });

  it('finds nothing in a pipeline that is not live', () => {
    expect(findFirstRunningStep(live([step(1, 'running')], 'success'))).toBeUndefined();
  });
});
