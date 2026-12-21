import useApiClient from '~/compositions/useApiClient';
import type { Pipeline, PipelineLog, PipelineStep } from '~/lib/api/types';
import { decode } from 'js-base64';
import type { Ref } from 'vue';
import { ref, watch } from 'vue';

import { classifyStepLogLine, locateFailure, stripAnsi } from './log-severity';

const STDERR_LOG_TYPE = 1;
const PROGRESS_LOG_TYPE = 4;

type LogReader = Pick<ReturnType<typeof useApiClient>, 'getLogs'>;

const logRequests = new Map<string, Promise<PipelineLog[]>>();

/**
 * Reads a step's persisted log, sharing a request that is already under way: a failed
 * pipeline asks for the same log from its header and from each mounted log view.
 */
export async function readStepLogs(
  api: LogReader,
  repoId: number,
  pipelineNumber: number,
  stepId: number,
): Promise<PipelineLog[]> {
  const key = `${repoId}/${pipelineNumber}/${stepId}`;
  const pending = logRequests.get(key);
  if (pending) {
    return pending;
  }
  const request = api.getLogs(repoId, pipelineNumber, stepId, { silent: true }).finally(() => {
    logRequests.delete(key);
  });
  logRequests.set(key, request);
  return request;
}

export interface FailureSummary {
  /** The first line the log view classifies as an error, as plain text. */
  line: string;
  /** The line saying why, when the log has one. */
  explanation?: string;
}

/** Reads what a step's log says about its failure. */
export function summarizeFailure(logs: readonly PipelineLog[] | null | undefined): FailureSummary | undefined {
  const entries = (logs ?? [])
    .filter((entry) => entry.type !== PROGRESS_LOG_TYPE)
    .map((entry) => ({ text: decode(entry.data ?? ''), isStderr: entry.type === STDERR_LOG_TYPE }));
  const located = locateFailure(
    entries,
    (entry) => classifyStepLogLine(entry.text, entry.isStderr) === 'error',
    (entry) => stripAnsi(entry.text),
  );
  return located && { line: stripAnsi(located.failure.text).trim(), explanation: located.explanation };
}

/** Tracks what the log of a failed step says went wrong, for showing beside its name. */
export function useFailureLine(
  repoId: Ref<number>,
  pipeline: Ref<Pipeline | undefined>,
  step: Ref<PipelineStep | undefined>,
) {
  const apiClient = useApiClient();
  const summary = ref<FailureSummary>();

  watch(
    () => step.value?.id,
    async (stepId) => {
      summary.value = undefined;
      const pipelineNumber = pipeline.value?.number;
      if (stepId === undefined || pipelineNumber === undefined) {
        return;
      }
      try {
        const logs = await readStepLogs(apiClient, repoId.value, pipelineNumber, stepId);
        if (step.value?.id === stepId) {
          summary.value = summarizeFailure(logs);
        }
      } catch {
        // The step name and exit code still say what failed.
      }
    },
    { immediate: true },
  );

  return summary;
}
