import { defineStore } from 'pinia';
import { computed, reactive, ref } from 'vue';
import type { Ref } from 'vue';

import useApiClient from '~/compositions/useApiClient';
import useConfig from '~/compositions/useConfig';
import { usePaginate } from '~/compositions/usePaginate';
import type { RequestOptions } from '~/lib/api/client';
import type { Repo, RepoPermissions } from '~/lib/api/types';

import { usePipelineStore } from './pipelines';

const PERMISSIONS_CACHE_MS = 5 * 60 * 1000;

function forgeRepoKey(repo: Pick<Repo, 'forge_id' | 'forge_remote_id'>) {
  return `${repo.forge_id}:${repo.forge_remote_id}`;
}

export const useRepoStore = defineStore('repos', () => {
  const apiClient = useApiClient();
  const pipelineStore = usePipelineStore();

  const repos: Map<number, Repo> = reactive(new Map());
  const ownedRepoIds = ref<number[]>([]);
  // Repos on the user's own list, which the user can remove from it.
  const listedRepoIds = ref<number[]>([]);
  const repoPermissions = new Map<number, { requestedAt: number; request: Promise<RepoPermissions | null> }>();

  // Everything the user can see on their linked forges, enabled or not. Kept
  // across dialog opens because a load fans out to every forge and can be slow.
  const availableRepos = ref<Repo[] | null>(null);
  const isLoadingAvailableRepos = ref(false);
  let availableReposRequest: Promise<void> | null = null;
  // Changes made while a load is running, which its response may predate.
  let changesDuringLoad: Map<string, Pick<Repo, 'id' | 'active'>> | null = null;

  const ownedRepos = computed(() =>
    [...repos.entries()].filter(([repoId]) => ownedRepoIds.value.includes(repoId)).map(([, repo]) => repo),
  );

  function getRepo(repoId: Ref<number>) {
    return computed(() => repos.get(repoId.value));
  }

  function setRepo(repo: Repo) {
    repos.set(repo.id, {
      ...repos.get(repo.id),
      ...repo,
    });
  }

  async function loadRepo(repoId: number, opts?: RequestOptions) {
    const repo = await apiClient.getRepo(repoId, opts);
    setRepo(repo);
    return repo;
  }

  function hydrateRepo(repo: Repo) {
    if (repo.last_pipeline) {
      pipelineStore.setPipeline(repo.id, repo.last_pipeline);
      repo.last_pipeline_number = repo.last_pipeline.number;
    }
    setRepo(repo);
  }

  // The repo list endpoints carry no permissions, so lists look them up per repo.
  // The lookup is shared because several rows can show the same repo, and resolves
  // to null on failure so callers keep actions hidden until the user is confirmed.
  async function fetchRepoPermissions(repoId: number) {
    try {
      return await apiClient.getRepoPermissions(repoId, { silent: true });
    } catch {
      repoPermissions.delete(repoId);
      return null;
    }
  }

  async function loadRepoPermissions(repoId: number) {
    const cached = repoPermissions.get(repoId);
    if (cached && Date.now() - cached.requestedAt < PERMISSIONS_CACHE_MS) {
      return cached.request;
    }
    const request = fetchRepoPermissions(repoId);
    repoPermissions.set(repoId, { requestedAt: Date.now(), request });
    return request;
  }

  async function loadRepos(all = false, includePublic = false, includeHidden = false) {
    const { user } = useConfig();
    const isAuthenticated = !!user;

    // For anonymous users, load public repos only
    if (!isAuthenticated) {
      const publicRepos = await apiClient.getPublicRepos();
      publicRepos.forEach(hydrateRepo);
      ownedRepoIds.value = publicRepos.map((repo) => repo.id);
      return;
    }

    // The available endpoint does not populate last_pipeline, so pipeline
    // status is only present in the active view.
    const _ownedRepos =
      (await (all ? apiClient.getAvailableRepos() : apiClient.getActiveRepos({ includeHidden }))) ?? [];
    // The list endpoint omits the flag on repos that are shown.
    _ownedRepos.forEach((repo) => hydrateRepo(all ? repo : { ...repo, hidden: !!repo.hidden }));
    listedRepoIds.value = all ? [] : _ownedRepos.map((repo) => repo.id);

    const displayedRepoIds = new Set(_ownedRepos.map((repo) => repo.id));

    // Optionally fold in all public repos the user is not a member of, so
    // logged-in users can browse the public instance like logged-out ones.
    if (includePublic) {
      const publicRepos = await apiClient.getPublicRepos();
      publicRepos.forEach((repo) => {
        hydrateRepo(repo);
        displayedRepoIds.add(repo.id);
      });
    }

    ownedRepoIds.value = [...displayedRepoIds];

    // If the current user is a system admin, also hydrate the store with all repos (paginated)
    const isSystemAdmin = !!user?.admin;
    if (isSystemAdmin) {
      const allRepos = await usePaginate<Repo>(async (page: number) =>
        apiClient.getAllRepos({ page }).then((r) => r ?? []),
      );
      allRepos.forEach((repo) => {
        if (repo.last_pipeline) {
          pipelineStore.setPipeline(repo.id, repo.last_pipeline);
          repo.last_pipeline_number = repo.last_pipeline.number;
        }
        setRepo(repo);
      });
    }
  }

  async function loadAvailableRepos() {
    if (availableReposRequest) {
      return availableReposRequest;
    }

    const changes = new Map<string, Pick<Repo, 'id' | 'active'>>();
    changesDuringLoad = changes;
    isLoadingAvailableRepos.value = true;

    availableReposRequest = (async () => {
      try {
        const loaded = (await apiClient.getAvailableRepos()) ?? [];
        availableRepos.value = loaded.map((repo) => ({ ...repo, ...changes.get(forgeRepoKey(repo)) }));
      } finally {
        availableReposRequest = null;
        changesDuringLoad = null;
        isLoadingAvailableRepos.value = false;
      }
    })();
    return availableReposRequest;
  }

  // Records an enable or disable everywhere the state is displayed. Call after
  // any API request which changes whether a repo is active.
  function setRepoActive(repo: Repo, active: boolean) {
    setRepo({ ...repo, active });

    const change = { id: repo.id, active };
    const key = forgeRepoKey(repo);
    changesDuringLoad?.set(key, change);

    const index = availableRepos.value?.findIndex((candidate) => forgeRepoKey(candidate) === key) ?? -1;
    if (availableRepos.value && index !== -1) {
      availableRepos.value[index] = { ...availableRepos.value[index], ...change };
    }
  }

  // Removes a repo from the user's list, or shows it again.
  async function setRepoHidden(repo: Repo, hidden: boolean) {
    await apiClient.setRepoHidden(repo.id, hidden);
    setRepo({ ...repo, hidden });
  }

  function resetAvailableRepos() {
    availableRepos.value = null;
  }

  return {
    repos,
    ownedRepos,
    ownedRepoIds,
    listedRepoIds,
    setRepoHidden,
    availableRepos,
    isLoadingAvailableRepos,
    getRepo,
    setRepo,
    setRepoActive,
    loadRepo,
    loadRepos,
    loadRepoPermissions,
    loadAvailableRepos,
    resetAvailableRepos,
  };
});
