import type { InjectionKey, Ref } from 'vue';
import { inject as vueInject, provide as vueProvide } from 'vue';
import type { LocationQueryRaw } from 'vue-router';

import type { Org, OrgPermissions, Pipeline, PipelineConfig, Repo, RepoPermissions } from '~/lib/api/types';

import type { TabsContext } from './useTabs';

// How the pipeline route's requests are doing, so a tab can tell "still loading" and
// "failed" from "this pipeline has none".
export interface PipelineLoadState {
  // The full record arrived, so an absent `workflows` means the pipeline has no steps.
  loaded: Ref<boolean>;
  loading: Ref<boolean>;
  error: Ref<unknown>;
  reload: () => Promise<void>;
  configsLoading: Ref<boolean>;
  configsError: Ref<unknown>;
  reloadConfigs: () => Promise<void>;
}

export interface InjectKeys {
  repo: Ref<Repo>;
  'repo-permissions': Ref<RepoPermissions>;
  'repo-list-query': Ref<LocationQueryRaw>;
  org: Ref<Org>;
  'org-permissions': Ref<OrgPermissions>;
  pipeline: Ref<Pipeline>;
  'pipeline-configs': Ref<PipelineConfig[] | undefined>;
  'pipeline-load': PipelineLoadState;
  tabs: TabsContext;
  pipelines: Ref<Pipeline[]>;
}

export function requiredInject<T extends keyof InjectKeys>(key: T): InjectKeys[T] {
  const value = vueInject<InjectKeys[T]>(key);
  if (value === undefined) {
    throw new Error(`Unexpected: ${key} should be provided at this place`);
  }
  return value;
}

export function provide<T extends keyof InjectKeys>(key: T, value: InjectKeys[T]): void {
  return vueProvide(key, value as T extends InjectionKey<infer V> ? V : InjectKeys[T]);
}
