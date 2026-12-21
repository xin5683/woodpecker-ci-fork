import type { Ref } from 'vue';
import { useListQuery } from '~/compositions/useListQuery';

interface ListFilters {
  search: Ref<string>;
  status: Ref<string>;
  event: Ref<string[]>;
  branch: Ref<string>;
  from: Ref<string>;
  to: Ref<string>;
  workflow: Ref<string[]>;
  cron: Ref<string[]>;
}

export function usePipelineListQuery(filters: ListFilters) {
  return useListQuery('repo', { ...filters });
}
