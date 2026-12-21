import { describe, expect, it } from 'vitest';

import type { Pipeline } from '~/lib/api/types';

import { failingRunName, findFailingRuns } from './failing-runs';

function run(number: number, status: string, overrides: Partial<Pipeline> = {}): Pipeline {
  return { number, status, event: 'push', branch: 'main', message: `commit ${number}`, ...overrides } as Pipeline;
}
const cron = (number: number, status: string, name: string) =>
  run(number, status, { event: 'cron' as Pipeline['event'], message: name });
const numbers = (runs: Pipeline[]) => runs.map((r) => r.number);

describe('findFailingRuns', () => {
  it('reports the branch while its newest run failed', () => {
    expect(numbers(findFailingRuns([run(2, 'failure'), run(1, 'success')], 'main'))).toEqual([2]);
  });

  it('forgets a failure once a newer run passes', () => {
    expect(findFailingRuns([run(1, 'failure'), run(2, 'success')], 'main')).toEqual([]);
  });

  it('keeps a failing cron job visible while another job passes', () => {
    const runs = [cron(4, 'success', 'pages'), cron(3, 'success', 'pages'), cron(2, 'failure', 'daily')];
    expect(numbers(findFailingRuns(runs, 'main'))).toEqual([2]);
  });

  it('reports each broken job and the branch separately', () => {
    const runs = [run(3, 'error'), cron(2, 'failure', 'daily'), cron(1, 'failure', 'nightly')];
    expect(numbers(findFailingRuns(runs, 'main'))).toEqual([3, 2, 1]);
  });

  it('reports only the newest failure of one job', () => {
    expect(numbers(findFailingRuns([cron(2, 'failure', 'daily'), cron(1, 'failure', 'daily')], 'main'))).toEqual([2]);
  });

  it('ignores pull requests and other branches', () => {
    const runs = [
      run(2, 'failure', { event: 'pull_request' as Pipeline['event'] }),
      run(1, 'failure', { branch: 'feature' }),
    ];
    expect(findFailingRuns(runs, 'main')).toEqual([]);
  });

  it('looks past runs that give no verdict', () => {
    expect(numbers(findFailingRuns([run(3, 'killed'), run(2, 'blocked'), run(1, 'failure')], 'main'))).toEqual([1]);
  });

  it('treats a run in progress as settling the question for now', () => {
    expect(findFailingRuns([run(2, 'running'), run(1, 'failure')], 'main')).toEqual([]);
  });
});

describe('failingRunName', () => {
  it('names a cron run after its job and anything else after its branch', () => {
    expect(failingRunName(cron(1, 'failure', 'daily'))).toBe('daily');
    expect(failingRunName(run(1, 'failure'))).toBe('main');
  });
});
