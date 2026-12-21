import { flushPromises } from '@vue/test-utils';
import type { Pipeline, PipelineLog, PipelineStep } from '~/lib/api/types';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import { readStepLogs, summarizeFailure, useFailureLine } from './useFailureLine';

const getLogs = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({ default: () => ({ getLogs }) }));

function entry(text: string, type = 0): PipelineLog {
  return { id: 1, step_id: 1, time: 0, line: 0, data: btoa(text), type };
}

describe('summarizeFailure', () => {
  it('returns the first error as plain text', () => {
    const logs = [entry('compiling'), entry('\u001B[31m--- FAIL: TestLimiter\u001B[0m'), entry('FAIL')];
    expect(summarizeFailure(logs)?.line).toBe('--- FAIL: TestLimiter');
  });

  it('agrees with the log view that agent progress is never an error', () => {
    expect(summarizeFailure([entry('error: pulling image', 4), entry('error: real', 1)])?.line).toBe('error: real');
  });

  it('finds nothing in a log without errors, or without a log', () => {
    expect(summarizeFailure([entry('all good')])).toBeUndefined();
    expect(summarizeFailure(null)).toBeUndefined();
  });

  it('carries the assertion printed under a failed test', () => {
    const logs = [
      entry('--- FAIL: TestLimiter (0.32s)'),
      entry('\u001B[0m    limiter_test.go:88: expected 429 after 100 requests, got 200\n'),
      entry('FAIL'),
    ];
    expect(summarizeFailure(logs)).toEqual({
      line: '--- FAIL: TestLimiter (0.32s)',
      explanation: 'limiter_test.go:88: expected 429 after 100 requests, got 200',
    });
  });

  it('reads past agent progress between the failure and its assertion', () => {
    const logs = [entry('--- FAIL: TestLimiter'), entry('uploading', 4), entry('    a_test.go:1: boom')];
    expect(summarizeFailure(logs)?.explanation).toBe('a_test.go:1: boom');
  });

  it('leaves the explanation out when the next line does not give one', () => {
    expect(summarizeFailure([entry('--- FAIL: TestLimiter'), entry('FAIL')])?.explanation).toBeUndefined();
    expect(summarizeFailure([entry('--- FAIL: TestLimiter')])?.explanation).toBeUndefined();
    expect(summarizeFailure([entry('Error: boom'), entry('    a_test.go:1: unrelated')])?.explanation).toBeUndefined();
  });
});

describe('readStepLogs', () => {
  beforeEach(() => {
    getLogs.mockReset();
  });

  it('shares a request that is under way, then asks again', async () => {
    getLogs.mockResolvedValue([]);
    await Promise.all([readStepLogs({ getLogs }, 1, 2, 3), readStepLogs({ getLogs }, 1, 2, 3)]);
    expect(getLogs).toHaveBeenCalledTimes(1);

    await readStepLogs({ getLogs }, 1, 2, 3);
    expect(getLogs).toHaveBeenCalledTimes(2);
  });
});

describe('useFailureLine', () => {
  const pipeline = ref({ number: 7 } as Pipeline);

  beforeEach(() => {
    getLogs.mockReset();
  });

  it('loads the line of the failed step and drops it for another step', async () => {
    getLogs.mockResolvedValue([entry('FAIL pkg/limiter')]);
    const step = ref<PipelineStep | undefined>({ id: 5 } as PipelineStep);

    const line = useFailureLine(ref(1), pipeline, step);
    await flushPromises();
    expect(getLogs).toHaveBeenCalledWith(1, 7, 5, { silent: true });
    expect(line.value?.line).toBe('FAIL pkg/limiter');

    step.value = undefined;
    await flushPromises();
    expect(line.value).toBeUndefined();
  });

  it('stays empty when the log cannot be read', async () => {
    getLogs.mockRejectedValue(new Error('gone'));

    const line = useFailureLine(ref(1), pipeline, ref({ id: 6 } as PipelineStep));
    await flushPromises();

    expect(line.value).toBeUndefined();
  });
});
