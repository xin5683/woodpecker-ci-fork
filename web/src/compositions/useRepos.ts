import { useStorage } from '@vueuse/core';
import { ref } from 'vue';

import type { Repo } from '~/lib/api/types';
import { usePipelineStore } from '~/store/pipelines';

// Failed first, then running, then success. No pipeline at all goes last.
const STATUS_ORDER: Record<string, number> = {
  failure: 0,
  error: 1,
  blocked: 2,
  started: 3,
  preparing: 3,
  running: 3,
  pending: 4,
  success: 5,
  skipped: 6,
  killed: 6,
  declined: 6,
};

function statusRank(repo: Repo): number {
  return STATUS_ORDER[repo.last_pipeline?.status ?? ''] ?? 99;
}

export default function useRepos() {
  const pipelineStore = usePipelineStore();
  const lastAccess = useStorage('crow:repo-last-access', new Map<number, number>());

  function repoWithLastPipeline(repo: Repo): Repo {
    if (repo.last_pipeline_number === undefined) {
      return repo;
    }

    if (repo.last_pipeline?.number === repo.last_pipeline_number) {
      return repo;
    }

    const lastPipeline = pipelineStore.getPipeline(ref(repo.id), ref(repo.last_pipeline_number)).value;

    return {
      ...repo,
      last_pipeline: lastPipeline,
    };
  }

  function sortReposByLastAccess(repos: Repo[]): Repo[] {
    return repos
      .filter((r) => lastAccess.value.get(r.id) !== undefined)
      .sort((a, b) => {
        const aLastAccess = lastAccess.value.get(a.id)!;
        const bLastAccess = lastAccess.value.get(b.id)!;

        return bLastAccess - aLastAccess;
      });
  }

  function sortReposByLastActivity(repos: Repo[]): Repo[] {
    return repos.sort((a, b) => {
      const aLastActivity = a.last_pipeline?.created ?? 0;
      const bLastActivity = b.last_pipeline?.created ?? 0;
      return bLastActivity - aLastActivity;
    });
  }

  function sortRepos(repos: Repo[], sortBy: string): Repo[] {
    switch (sortBy) {
      case 'alphabetical':
        return repos.toSorted((a, b) => a.name.localeCompare(b.name));
      case 'status':
        return repos.toSorted((a, b) => statusRank(a) - statusRank(b));
      case 'last_pipeline':
      default:
        return sortReposByLastActivity(repos);
    }
  }

  function updateLastAccess(repoId: number) {
    lastAccess.value.set(repoId, Date.now());
  }

  return {
    sortReposByLastAccess,
    sortReposByLastActivity,
    sortRepos,
    repoWithLastPipeline,
    updateLastAccess,
  };
}
