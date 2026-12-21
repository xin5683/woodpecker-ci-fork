<template>
  <Scaffold fluid-content>
    <template #title>
      {{ $t('repositories.title') }}
    </template>

    <template v-if="isAuthenticated" #headerActions>
      <Button size="sm" @click="repositoryDialog.open()">
        <Icon name="plus" class="mr-2 h-4 w-4" />
        {{ $t('repo.add') }}
      </Button>
    </template>

    <div class="mx-auto px-3 py-4 sm:px-4 space-y-4 w-full max-w-8xl overflow-y-auto flex-1">
      <ListToolbar
        v-model:search="search"
        :search-placeholder="$t('list_rows.search_repositories')"
        :filter-count="activeFilterCount + (onlyFailing ? 1 : 0)"
        :disabled="Boolean(loadError)"
        @clear-filters="clearToolbarFilters"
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
          <!-- Only show filter button for authenticated users -->
          <RepoFilterButton
            v-if="isAuthenticated"
            :owners="organizationOwners"
            :selected-owners="selectedOwners"
            :show-all-repos="showAllRepos"
            :show-public-repos="showPublicRepos"
            :show-hidden-repos="showHiddenRepos"
            :active-filter-count="activeFilterCount"
            @toggle-owner="toggleOwner"
            @toggle-show-all="showAllRepos = !showAllRepos"
            @toggle-show-public="showPublicRepos = !showPublicRepos"
            @toggle-show-hidden="showHiddenRepos = !showHiddenRepos"
            @clear-filters="clearAllFilters"
          />
        </template>
        <template #view>
          <RepoSortButton v-model:sort-by="sortBy" />
        </template>
      </ListToolbar>

      <PageState
        :loading="loading"
        :error="loadError"
        :empty="reposLastActivity.length === 0 && pinnedRepos.length === 0"
        :error-title="$t('repositories.load_failed')"
        @retry="reload"
      >
        <template #skeleton><RepoListSkeleton /></template>
        <template #empty>
          <EmptyState v-if="!isAuthenticated" icon="repo" :title="$t('repositories.no_public')">
            <Button as-child>
              <router-link :to="`/login?url=${route.fullPath}`">{{ $t('login') }}</router-link>
            </Button>
          </EmptyState>
          <ZeroResults v-else-if="hasActiveFilters" @clear="resetFilters" />
          <EmptyState v-else icon="repo" :title="$t('no_repos')" :description="$t('repositories.none_desc')">
            <Button size="sm" @click="repositoryDialog.open()">{{ $t('repo.add') }}</Button>
          </EmptyState>
        </template>
        <!-- Authenticated: show pinned + unpinned sections -->
        <div v-if="isAuthenticated && search === '' && filteredRepos.length > 0" class="flex flex-col gap-6 w-full">
          <!-- Pinned Repos Section -->
          <div v-if="pinnedRepos.length > 0" class="flex flex-col gap-4 w-full">
            <div>
              <h2 class="heading-section">{{ $t('repositories.pinned.title') }}</h2>
              <span class="text-muted-foreground">{{ $t('repositories.pinned.desc') }}</span>
            </div>
            <ListGrid :label="$t('repositories.pinned.title')" :columns="repoColumns">
              <VueDraggable
                :model-value="pinnedRepos"
                handle=".drag-handle"
                ghost-class="opacity-50"
                :animation="200"
                class="flex flex-col gap-0 w-full"
                @update:model-value="handleReorder"
              >
                <RepoItem
                  v-for="repo in pinnedRepos"
                  :key="repo.id"
                  :repo="repo"
                  :is-pinned="true"
                  :can-pin="true"
                  :show-drag-handle="true"
                  :can-hide="canHide(repo.id)"
                  @toggle-pin="handleTogglePin(repo.id)"
                />
              </VueDraggable>
            </ListGrid>
          </div>

          <!-- All Repos Section -->
          <ListGrid class="flex flex-col gap-0 w-full" :label="$t('repositories.title')" :columns="repoColumns">
            <RepoItem
              v-for="repo in reposLastActivity"
              :key="repo.id"
              :repo="repo"
              :is-pinned="isPinned(repo.id)"
              :can-pin="canPin"
              :can-hide="canHide(repo.id)"
              @toggle-pin="handleTogglePin(repo.id)"
            />
          </ListGrid>
        </div>

        <!-- Anonymous or search active: simple list -->
        <div v-else class="flex flex-col w-full">
          <ListGrid class="flex flex-col gap-0 w-full" :label="$t('repositories.title')" :columns="repoColumns">
            <RepoItem
              v-for="repo in reposLastActivity"
              :key="repo.id"
              :repo="repo"
              :is-pinned="isAuthenticated && isPinned(repo.id)"
              :can-pin="isAuthenticated && canPin"
              :can-hide="isAuthenticated && canHide(repo.id)"
              @toggle-pin="handleTogglePin(repo.id)"
            />
          </ListGrid>
        </div>
      </PageState>
    </div>
  </Scaffold>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';
import { VueDraggable } from 'vue-draggable-plus';

import Icon from '~/components/atomic/Icon.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import ZeroResults from '~/components/layout/ZeroResults.vue';
import ListGrid from '~/components/layout/ListGrid.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import PageState from '~/components/layout/PageState.vue';
import RepoListSkeleton from '~/components/layout/RepoListSkeleton.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import { useRepoColumns, useRepoListControls, useRepoListQuery } from '~/components/repo/useRepoListControls';
import RepoItem from '~/components/repo/RepoItem.vue';
import RepoFilterButton from '~/components/repo/RepoFilterButton.vue';
import RepoSortButton from '~/components/repo/RepoSortButton.vue';
import { Button } from '~/components/ui/button';
import { useAsyncData } from '~/compositions/useAsyncData';
import useAuthentication from '~/compositions/useAuthentication';
import useRepos from '~/compositions/useRepos';
import { useRepoSearch } from '~/compositions/useRepoSearch';
import { useRepoFilters } from '~/compositions/useRepoFilters';
import { usePinnedRepos } from '~/compositions/usePinnedRepos';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useGlobalDialogs } from '~/compositions/useGlobalDialogs';
import useNotifications from '~/compositions/useNotifications';
import { filterButtonClass } from '~/lib/utils';
import { useRepoStore } from '~/store/repos';

const route = useRoute();
const { isAuthenticated } = useAuthentication();
const { repositoryDialog } = useGlobalDialogs();

const repoStore = useRepoStore();
const notifications = useNotifications();

const { sortRepos, repoWithLastPipeline } = useRepos();
const {
  selectedOwners,
  showAllRepos,
  showPublicRepos,
  showHiddenRepos,
  activeFilterCount,
  filterReposByOwner,
  toggleOwner,
  clearAllFilters,
} = useRepoFilters();
const { isPinned, canPin, togglePin, getPinnedRepos, getUnpinnedRepos, reorderPins } = usePinnedRepos();

// Sort state with localStorage persistence
const { sortBy, onlyFailing, filterByStatus } = useRepoListControls();

// Repos the user removed from their list come back only with the filter on.
const allRepos = computed(() =>
  repoStore.ownedRepos.filter((r) => showHiddenRepos.value || !r.hidden).map((r) => repoWithLastPipeline(r)),
);

// Extract unique owners from all repos (including user's own repos)
const organizationOwners = computed(() => {
  const owners = new Set<string>();
  allRepos.value.forEach((repo) => {
    owners.add(repo.owner);
  });
  return [...owners].toSorted();
});

// Apply owner filter
const filteredRepos = computed(() => filterByStatus(filterReposByOwner(allRepos.value)));

// Apply search to all filtered repos
const search = ref('');
useRepoListQuery('repos', search, onlyFailing);
const repoColumns = useRepoColumns();
const { searchedRepos } = useRepoSearch(filteredRepos, search);

// Separate pinned and unpinned repos (only when not searching)
const pinnedRepos = computed(() => (search.value === '' ? getPinnedRepos(searchedRepos.value || []) : []));
const unpinnedRepos = computed(() =>
  search.value === '' ? getUnpinnedRepos(searchedRepos.value || []) : searchedRepos.value || [],
);

// Sort repos based on selected sort option
const reposLastActivity = computed(() => sortRepos(unpinnedRepos.value || [], sortBy.value));

const {
  loading,
  error: loadError,
  reload,
} = useAsyncData(() => repoStore.loadRepos(showAllRepos.value, showPublicRepos.value, showHiddenRepos.value));

// Reload repos when the source filters change
watch([showAllRepos, showPublicRepos, showHiddenRepos], reload);

const hasActiveFilters = computed(() => search.value !== '' || onlyFailing.value || activeFilterCount.value > 0);

function clearToolbarFilters() {
  onlyFailing.value = false;
  clearAllFilters();
}

function resetFilters() {
  search.value = '';
  clearToolbarFilters();
}

const { t } = useI18n();

// Handle pin toggle with error notifications
function handleTogglePin(repoId: number) {
  const result = togglePin(repoId);
  if (!result.success && result.error) {
    notifications.notify({
      title: t('repositories.pin_limit_reached'),
      text: result.error,
      type: 'error',
    });
  }
}

// Only repos on the user's own list can be removed from it.
function canHide(repoId: number) {
  return repoStore.listedRepoIds.includes(repoId);
}

// Handle drag-and-drop reorder of pinned repos
function handleReorder(reorderedRepos: typeof pinnedRepos.value) {
  const newOrder = reorderedRepos.map((repo) => repo.id);
  reorderPins(newOrder);
}

useCrowTitle(computed(() => [t('repositories.title')]));
</script>
