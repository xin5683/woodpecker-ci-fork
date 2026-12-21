<template>
  <Scaffold v-if="org && orgPermissions">
    <template #title> {{ org.name }} </template>
    <template #headerActions>
      <IconButton
        v-if="orgPermissions.admin"
        icon="settings"
        :to="{ name: org.is_user ? 'user' : 'org-settings-secrets' }"
        :title="$t('settings')"
      />
    </template>
    <ListToolbar
      v-model:search="search"
      :search-placeholder="$t('list_rows.search_repositories')"
      class="mb-4"
      :filter-count="onlyFailing ? 1 : 0"
      @clear-filters="onlyFailing = false"
    >
      <template #filters>
        <Button
          variant="outline"
          size="sm"
          :class="filterButtonClass(onlyFailing)"
          :aria-pressed="onlyFailing"
          @click="onlyFailing = !onlyFailing"
        >
          <Icon name="alert" class="mr-2 size-4" />{{ $t('list_rows.failing_now') }}
        </Button>
      </template>
      <template #view>
        <RepoSortButton v-model:sort-by="sortBy" />
      </template>
    </ListToolbar>
    <PageState
      :loading="loading"
      :error="loadError"
      :empty="reposLastActivity.length === 0"
      :error-title="$t('repositories.load_failed')"
      @retry="reload"
    >
      <template #empty>
        <ZeroResults v-if="search || onlyFailing" @clear="clearOrgFilters" />
        <EmptyState v-else icon="repo" :title="$t('repo.user_none')">
          <Button as-child variant="outline" size="sm">
            <router-link :to="{ name: 'repos' }">{{ $t('not_found.back_repos') }}</router-link>
          </Button>
        </EmptyState>
      </template>
      <ListGrid class="flex flex-col gap-0" :label="$t('repositories.title')" :columns="repoColumns">
        <RepoItem v-for="repo in reposLastActivity" :key="repo.id" :repo="repo" hide-owner />
      </ListGrid>
    </PageState>
  </Scaffold>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useRepoColumns, useRepoListControls, useRepoListQuery } from '~/components/repo/useRepoListControls';
import Icon from '~/components/atomic/Icon.vue';
import { filterButtonClass } from '~/lib/utils';
import IconButton from '~/components/atomic/IconButton.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import ZeroResults from '~/components/layout/ZeroResults.vue';
import ListGrid from '~/components/layout/ListGrid.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import PageState from '~/components/layout/PageState.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import RepoItem from '~/components/repo/RepoItem.vue';
import RepoSortButton from '~/components/repo/RepoSortButton.vue';
import { Button } from '~/components/ui/button';
import { useAsyncData } from '~/compositions/useAsyncData';
import { requiredInject } from '~/compositions/useInjectProvide';
import useRepos from '~/compositions/useRepos';
import { useRepoSearch } from '~/compositions/useRepoSearch';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useRepoStore } from '~/store/repos';

const repoStore = useRepoStore();
const { repoWithLastPipeline, sortRepos } = useRepos();

const org = requiredInject('org');
const orgPermissions = requiredInject('org-permissions');

const search = ref('');
const { sortBy, onlyFailing, filterByStatus } = useRepoListControls();
useRepoListQuery('org', search, onlyFailing);
const repoColumns = useRepoColumns();
const repos = computed(() =>
  [...repoStore.repos.values()].filter((repo) => repo.org_id === org.value?.id).map(repoWithLastPipeline),
);
const { searchedRepos } = useRepoSearch(
  computed(() => filterByStatus(repos.value)),
  search,
);
function clearOrgFilters() {
  search.value = '';
  onlyFailing.value = false;
}

const reposLastActivity = computed(() => sortRepos(searchedRepos.value || [], sortBy.value));

// TODO: load only org repos
const { loading, error: loadError, reload } = useAsyncData(() => repoStore.loadRepos());

const { t } = useI18n();
useCrowTitle(computed(() => [t('repositories.title'), org.value.name]));
</script>
