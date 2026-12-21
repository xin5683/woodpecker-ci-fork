import { describe, expect, it } from 'vitest';

import type { PipelineStatus } from '~/lib/api/types';
import { countGraphStates, graphState } from '~/lib/pipeline-graph-state';

describe('pipeline-graph-state', () => {
  it.each([
    ['running', 'running'],
    ['started', 'running'],
    ['preparing', 'running'],
    ['failure', 'failed'],
    ['error', 'failed'],
    ['blocked', 'waiting'],
    ['success', 'passed'],
    ['pending', 'pending'],
    ['killed', 'cancelled'],
    ['skipped', 'skipped'],
    ['declined', 'skipped'],
  ])('maps %s to %s', (status, expected) => {
    expect(graphState(status as PipelineStatus)).toBe(expected);
  });

  it('counts states in display order and omits zeros', () => {
    expect(countGraphStates(['passed', 'running', 'passed', 'failed'])).toEqual([
      { state: 'running', count: 1 },
      { state: 'failed', count: 1 },
      { state: 'passed', count: 2 },
    ]);
  });
});
