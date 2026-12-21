import type { Pipeline, PipelineStep } from '~/lib/api/types';
import { StepType } from '~/lib/api/types';
import { getLatestAttempts } from '~/lib/pipeline-utils';
import { isFailingStep } from '~/lib/step-skip-reason';

/**
 * Finds the step that explains why a pipeline failed: the first failing step of
 * the latest attempt of each workflow. Steps allowed to fail are passed over,
 * since they did not fail the pipeline.
 */
export function findFirstFailedStep(pipeline: Pipeline | undefined): PipelineStep | undefined {
  if (pipeline?.status !== 'failure' && pipeline?.status !== 'error') {
    return undefined;
  }

  const workflows = getLatestAttempts(pipeline.workflows ?? []).toSorted((a, b) => a.pid - b.pid);
  for (const workflow of workflows) {
    const step = workflow.children?.toSorted((a, b) => a.pid - b.pid).find(isFailingStep);
    if (step) {
      return step;
    }
  }
  return undefined;
}

/**
 * Finds the step a live pipeline is working on: the first running step of the latest
 * attempt of each workflow. Services keep running beside the steps that use them, so
 * they never count.
 */
export function findFirstRunningStep(pipeline: Pipeline | undefined): PipelineStep | undefined {
  if (pipeline?.status !== 'running' && pipeline?.status !== 'started') {
    return undefined;
  }

  const workflows = getLatestAttempts(pipeline.workflows ?? []).toSorted((a, b) => a.pid - b.pid);
  for (const workflow of workflows) {
    const step = workflow.children
      ?.toSorted((a, b) => a.pid - b.pid)
      .find((child) => (child.state === 'running' || child.state === 'preparing') && child.type !== StepType.Service);
    if (step) {
      return step;
    }
  }
  return undefined;
}
