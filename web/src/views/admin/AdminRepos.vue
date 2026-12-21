<template>
  <Settings :title="$t('admin.settings.repos.repos')" :description="$t('admin.settings.repos.desc')">
    <template #headerActions>
      <Button
        v-if="can('repos:repair')"
        variant="outline"
        :disabled="isRepairingRepos"
        @click="showRepairDialog = true"
      >
        {{ $t('admin.settings.repos.repair.repair') }}
      </Button>
    </template>

    <div class="space-y-4">
      <RepoTable
        :loading="loading"
        :error="error"
        :repos="data"
        :search-term="searchTerm"
        :can-manage="isAdmin"
        :is-bulk-updating="isBulkDisabling || isBulkDeleting"
        @update:search-term="searchTerm = $event"
        @bulk-disable="handleBulkDisable"
        @bulk-delete="handleBulkDelete"
        @retry="reload"
      />

      <!-- Pagination Controls -->
      <div v-if="data && data.length > 0 && (page > 1 || canGoNext)" class="flex items-center justify-center gap-2">
        <Button variant="outline" size="sm" :disabled="page === 1 || loading" @click="previousPage">
          <Icon name="chevron-left" class="h-4 w-4" />
          {{ $t('admin.settings.entities.previous') }}
        </Button>
        <span class="text-sm text-muted-foreground"> {{ $t('admin.settings.entities.page') }} {{ page }} </span>
        <Button variant="outline" size="sm" :disabled="!canGoNext || loading" @click="nextPage">
          {{ $t('admin.settings.entities.next') }}
          <Icon name="chevron-right" class="h-4 w-4" />
        </Button>
      </div>
    </div>
    <Dialog v-model:open="showRepairDialog"
      ><DialogContent
        ><DialogHeader>
          <DialogTitle>{{ $t('admin.settings.repos.repair.repair') }}</DialogTitle>
          <DialogDescription>{{ $t('list_rows.repair_description') }}</DialogDescription> </DialogHeader
        ><DialogFooter
          ><Button variant="outline" :disabled="isRepairingRepos" @click="showRepairDialog = false">{{
            $t('cancel')
          }}</Button>
          <Button :disabled="isRepairingRepos" @click="repairRepos"
            ><Icon v-if="isRepairingRepos" name="spinner" class="animate-spin" />{{
              $t('admin.settings.repos.repair.repair')
            }}</Button
          >
        </DialogFooter></DialogContent
      ></Dialog
    >
  </Settings>
</template>

<script lang="ts" setup>
import { watchDebounced } from '@vueuse/core';
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import RepoTable from '~/components/admin/RepoTable.vue';
import Settings from '~/components/layout/Settings.vue';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '~/components/ui/dialog';
import { Button } from '~/components/ui/button';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useNotifications from '~/compositions/useNotifications';
import usePermissions from '~/compositions/usePermissions';
import { usePaginationWithPages } from '~/compositions/usePaginate';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import type { Repo } from '~/lib/api/types';
import { useRepoStore } from '~/store/repos';

const apiClient = useApiClient();
const repoStore = useRepoStore();
// Disabling and deleting repos goes through the per-repo admin routes, which only instance admins pass for every repo.
const { can, isAdmin } = usePermissions();
const notifications = useNotifications();
const { t } = useI18n();

const searchTerm = ref('');
const showRepairDialog = ref(false);

const PAGE_SIZE = 15;
const API_PAGE_LIMIT = 50;

// The endpoint has no search, so a search walks every repository once and pages through the matches.
async function loadMatchingRepos(term: string): Promise<Repo[]> {
  const matches: Repo[] = [];
  for (let page = 1; ; page += 1) {
    const repos = (await apiClient.getAllRepos({ page, perPage: API_PAGE_LIMIT })) ?? [];
    matches.push(...repos.filter((repo) => repo.full_name.toLowerCase().includes(term)));
    if (repos.length < API_PAGE_LIMIT) return matches;
  }
}

const matchCount = ref<number | null>(null);

async function loadRepos(page: number): Promise<Repo[] | null> {
  const term = searchTerm.value.trim().toLowerCase();
  if (term === '') {
    matchCount.value = null;
    return apiClient.getAllRepos({ page });
  }
  const matches = await loadMatchingRepos(term);
  matchCount.value = matches.length;
  return matches.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
}

const { page, data, hasMore, loading, error, nextPage, previousPage, resetPage, reload } = usePaginationWithPages(
  loadRepos,
  {
    pageSize: PAGE_SIZE,
  },
);

// A full last page looks like there is more, but a search knows its total.
const canGoNext = computed(
  () => hasMore.value && (matchCount.value === null || page.value * PAGE_SIZE < matchCount.value),
);

// Reload when search changes
watchDebounced(
  searchTerm,
  async () => {
    await resetPage();
  },
  { debounce: 300 },
);

const { doSubmit: repairRepos, isLoading: isRepairingRepos } = useAsyncAction(async () => {
  await apiClient.repairAllRepos();
  showRepairDialog.value = false;
  notifications.notify({ title: t('admin.settings.repos.repair.notify_text_success'), type: 'success' });
});

const { doSubmit: handleBulkDisable, isLoading: isBulkDisabling } = useAsyncAction(async (repos: Repo[]) => {
  let successCount = 0;
  const failedRepos: string[] = [];

  for (const repo of repos) {
    try {
      await apiClient.deleteRepo(repo.id, false); // false = disable, not delete
      repoStore.setRepoActive(repo, false);
      successCount++;
    } catch (error) {
      failedRepos.push(repo.full_name);
      console.error('Failed to disable repo:', repo.full_name, error);
    }
  }

  if (successCount > 0) {
    notifications.notify({
      title: t('admin.settings.repos.bulk_disable_success', { count: successCount }),
      type: 'success',
    });
  }

  if (failedRepos.length > 0) {
    notifications.notify({
      title: t('notify_title_error'),
      text: `${t('admin.settings.repos.bulk_disable_failed', { count: failedRepos.length })}: ${failedRepos.join(', ')}`,
      type: 'error',
      duration: 10000,
    });
  }

  await resetPage();
});

const { doSubmit: handleBulkDelete, isLoading: isBulkDeleting } = useAsyncAction(async (repos: Repo[]) => {
  let successCount = 0;
  const failedRepos: string[] = [];

  for (const repo of repos) {
    try {
      await apiClient.deleteRepo(repo.id, true); // true = delete completely
      repoStore.setRepoActive(repo, false);
      successCount++;
    } catch (error) {
      failedRepos.push(repo.full_name);
      console.error('Failed to delete repo:', repo.full_name, error);
    }
  }

  if (successCount > 0) {
    notifications.notify({
      title: t('admin.settings.repos.bulk_delete_success', { count: successCount }),
      type: 'success',
    });
  }

  if (failedRepos.length > 0) {
    notifications.notify({
      title: t('notify_title_error'),
      text: `${t('admin.settings.repos.bulk_delete_failed', { count: failedRepos.length })}: ${failedRepos.join(', ')}`,
      type: 'error',
      duration: 10000,
    });
  }

  await resetPage();
});

useCrowTitle(computed(() => [t('admin.settings.repos.repos'), t('admin.settings.settings')]));
</script>
