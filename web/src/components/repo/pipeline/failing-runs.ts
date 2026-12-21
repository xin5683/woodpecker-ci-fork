import type CrowClient from '~/lib/api';
import type { Pipeline, PipelineStatus, Repo } from '~/lib/api/types';

// These say nothing about whether the code works, so an older result still stands.
const NO_VERDICT: PipelineStatus[] = ['killed', 'skipped', 'declined', 'pending', 'blocked'];

const HISTORY_SIZE = 50;

/** What a run answers for: its cron job, or otherwise the default branch itself. */
function subject(run: Pipeline): string {
  return run.event === 'cron' ? `cron:${run.message}` : 'branch';
}

/**
 * The newest run of everything on the default branch that is broken right now. Cron jobs
 * count separately, so a job that keeps failing is not hidden by another one passing.
 * Pull requests are left out, since they say nothing about the default branch.
 */
export function findFailingRuns(runs: Pipeline[], defaultBranch: string): Pipeline[] {
  const settled = new Set<string>();
  const failing: Pipeline[] = [];

  for (const run of runs.toSorted((a, b) => b.number - a.number)) {
    const isDefaultBranch = run.branch === defaultBranch && ['push', 'cron', 'manual'].includes(run.event);
    const key = subject(run);
    if (!isDefaultBranch || NO_VERDICT.includes(run.status) || settled.has(key)) continue;

    settled.add(key);
    if (run.status === 'failure' || run.status === 'error') failing.push(run);
  }
  return failing;
}

/**
 * The default branch's own history, which pull request runs can push out of the loaded list.
 * Cron jobs get their own window, so a weekly job stays visible behind daily pushes.
 */
export async function loadDefaultBranchRuns(apiClient: CrowClient, repo: Repo): Promise<Pipeline[]> {
  const load = async (event: string) =>
    apiClient.getPipelineList(repo.id, { branch: repo.default_branch, event, perPage: HISTORY_SIZE }, { silent: true });
  return (await Promise.all([load('push,manual'), load('cron')])).flat();
}

/** Combines fetched history with the live list, whose copy of a run is always the fresher one. */
export function mergeRuns(history: Pipeline[], live: Pipeline[]): Pipeline[] {
  return [...new Map([...history, ...live].map((run) => [run.number, run])).values()];
}

export function failingRunName(run: Pipeline): string {
  return run.event === 'cron' ? run.message : run.branch;
}
