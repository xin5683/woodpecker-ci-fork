import { useStorage } from '@vueuse/core';
import { computed, ref } from 'vue';
import type { Ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useListQuery } from '~/compositions/useListQuery';
import type { Repo } from '~/lib/api/types';

export function useRepoListControls() {
  const sortBy = useStorage<string>('crow:repos-sort-by', 'status');
  const onlyFailing = ref(false);
  function filterByStatus(repos: Repo[]): Repo[] {
    return repos.filter(
      (repo) => !onlyFailing.value || (repo.last_pipeline && ['failure', 'error'].includes(repo.last_pipeline.status)),
    );
  }
  return { sortBy, onlyFailing, filterByStatus };
}

export function useRepoListQuery(routeName: string, search: Ref<string>, onlyFailing: Ref<boolean>) {
  useListQuery(routeName, {
    search,
    failing: computed({
      get: () => (onlyFailing.value ? 'true' : ''),
      set: (value) => {
        onlyFailing.value = value === 'true';
      },
    }),
  });
}

export function useRepoColumns() {
  const { t } = useI18n();
  return computed(() => [
    t('list_rows.columns.status'),
    t('list_rows.columns.repository'),
    t('list_rows.columns.branch'),
    t('list_rows.columns.duration'),
    t('list_rows.columns.age'),
    t('list_rows.columns.actions'),
  ]);
}
