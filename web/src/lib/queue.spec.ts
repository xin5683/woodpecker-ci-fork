import { describe, expect, it } from 'vitest';

import { compareQueueTasks, inBatches, matchesQueueSearch, queueCauses } from './queue';
import type { QueueTask } from './queue';

function task(overrides: Partial<QueueTask>): QueueTask {
  return {
    id: '1',
    pid: 1,
    name: 'build',
    labels: {},
    dependencies: [],
    dep_status: {},
    run_on: [],
    agent_id: 0,
    agent_name: '',
    pipeline_id: 1,
    pipeline_number: 1,
    repo_id: 1,
    pipeline_created: 100,
    pipeline_started: 0,
    status: 'pending',
    ...overrides,
  };
}

describe('queueCauses', () => {
  it('counts a missing label once, however many tasks it holds back', () => {
    const noGpu = { reason: 'no_agent' as const, missing_labels: { gpu: 'nvidia' }, agent_count: 0 };
    const causes = queueCauses([
      task({ id: '1', placement: noGpu }),
      task({ id: '2', placement: noGpu }),
      task({ id: '3', placement: { reason: 'agents_offline', agent_count: 1, agents: ['mac'] } }),
    ]);

    expect(causes.map((cause) => [cause.kind, cause.count])).toEqual([
      ['no_agent', 2],
      ['agents_offline', 1],
    ]);
    expect(causes[0].labels).toEqual(['gpu=nvidia']);
    expect([...causes[0].taskIds]).toEqual(['1', '2']);
  });

  it('keeps count of agents it does not name', () => {
    const [cause] = queueCauses([
      task({ placement: { reason: 'agents_disabled', agent_count: 5, agents: ['a', 'b', 'c'] } }),
    ]);

    expect(cause.moreAgents).toBe(2);
  });

  it('does not treat busy agents or an autoscaler as a problem', () => {
    expect(
      queueCauses([
        task({ id: '1', placement: { reason: 'agents_busy', agent_count: 2 } }),
        task({ id: '2', placement: { reason: 'autoscaler', agent_count: 1, agents: ['pool'] } }),
      ]),
    ).toEqual([]);
  });

  it('files a stuck task without a placement problem under its stuck reason', () => {
    const causes = queueCauses([
      task({ id: '1', stuck_reason: 'waited_too_long', placement: { reason: 'agents_busy', agent_count: 2 } }),
      task({ id: '2', status: 'waiting_on_deps', stuck_reason: 'blocked' }),
    ]);

    expect(causes.map((cause) => cause.kind)).toEqual(['blocked', 'waited_too_long']);
  });

  it('names the placement of a stuck task rather than its age', () => {
    const [cause] = queueCauses([
      task({ stuck_reason: 'waited_too_long', placement: { reason: 'no_agent', agent_count: 0 } }),
    ]);

    expect(cause.kind).toBe('no_agent');
  });
});

describe('matchesQueueSearch', () => {
  const found = task({ name: 'Build', agent_name: 'linux-01', labels: { gpu: 'nvidia' } });

  it.each(['build', 'LINUX', 'nvidia', 'gpu=nv'])('finds %s', (query) => {
    expect(matchesQueueSearch(found, query)).toBeTruthy();
  });

  it('misses what the task does not have', () => {
    expect(matchesQueueSearch(found, 'windows')).toBeFalsy();
  });
});

describe('compareQueueTasks', () => {
  it('puts the task that waited longest first', () => {
    const older = task({ pipeline_created: 1 });
    const newer = task({ pipeline_created: 2 });

    expect([newer, older].toSorted((a, b) => compareQueueTasks('time', a, b))).toEqual([older, newer]);
  });
});

describe('inBatches', () => {
  it('splits a large cancel into the batches the server accepts', () => {
    const ids = Array.from({ length: 501 }, (_, index) => String(index));

    expect(inBatches(ids, 500).map((batch) => batch.length)).toEqual([500, 1]);
  });

  it('has nothing to send for an empty list', () => {
    expect(inBatches([], 500)).toEqual([]);
  });
});
