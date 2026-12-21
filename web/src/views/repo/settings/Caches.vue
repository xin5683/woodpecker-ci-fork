<template>
  <Settings
    :title="$t('repo.settings.caches.caches')"
    :description="$t('repo.settings.caches.desc')"
    docs-url="usage/caching"
  >
    <template v-if="hasEntries" #headerActions>
      <AlertDialog>
        <AlertDialogTrigger as-child>
          <Button variant="destructive-outline" :disabled="isDeletingAll || isDeleting" data-testid="delete-all-caches">
            <Icon v-if="isDeletingAll" name="loading" class="mr-2 h-4 w-4 animate-spin" />
            <Icon v-else name="trash" class="mr-2 h-4 w-4" />
            {{ $t('repo.settings.caches.delete_all') }}
          </Button>
        </AlertDialogTrigger>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{{ $t('repo.settings.caches.delete_all') }}</AlertDialogTitle>
            <AlertDialogDescription>
              {{ $t('repo.settings.caches.delete_all_confirm', { count: caches?.entries.length ?? 0 }) }}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
            <AlertDialogAction variant="destructive" data-testid="confirm-delete-all-caches" :action="deleteAllCaches">
              {{ $t('delete') }}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </template>

    <!-- Loading State -->
    <div v-if="isLoading && !caches" role="status" aria-busy="true" data-testid="caches-loading">
      <span class="sr-only">{{ $t('loading') }}</span>
      <ListSkeleton :rows="3" />
    </div>

    <ErrorState v-else-if="loadError && !caches" :error="loadError" @retry="loadCaches" />

    <!-- Caching disabled on the server -->
    <Alert v-else-if="caches && !caches.enabled" data-testid="caches-disabled">
      <Icon name="ph:info" class="h-4 w-4" />
      <AlertTitle>{{ $t('repo.settings.caches.disabled_title') }}</AlertTitle>
      <AlertDescription>
        <i18n-t keypath="repo.settings.caches.disabled_desc" tag="span">
          <code>{{ cacheBackendEnv }}</code>
        </i18n-t>
      </AlertDescription>
    </Alert>

    <!-- Empty State -->
    <div v-else-if="caches && !hasEntries" class="text-center py-12 text-muted-foreground" data-testid="caches-empty">
      <Icon name="cache" class="h-12 w-12 mx-auto mb-3 opacity-50" />
      <p class="text-base">{{ $t('repo.settings.caches.none') }}</p>
    </div>

    <div v-else-if="caches" class="space-y-3 text-foreground">
      <p class="text-sm text-muted-foreground" data-testid="caches-total-size">
        {{
          $t('repo.settings.caches.total_size', { size: formatCacheSize(caches.size), count: caches.entries.length })
        }}
      </p>
      <p v-if="caches.usage && restores > 0" class="text-sm text-muted-foreground" data-testid="caches-hit-rate">
        {{ $t('repo.settings.caches.hit_rate_30d', { rate: formatHitRate(cacheHitRate(caches.usage)), restores }) }}
      </p>

      <div class="rounded-md border">
        <Table stacked>
          <TableHeader>
            <TableRow>
              <TableHead sortable :sorted="sortedBy('key')" @sort="toggleSort('key')">{{
                $t('repo.settings.caches.key')
              }}</TableHead>
              <TableHead>{{ $t('repo.settings.caches.scope') }}</TableHead>
              <TableHead class="text-right" sortable :sorted="sortedBy('size')" @sort="toggleSort('size')">{{
                $t('repo.settings.caches.size')
              }}</TableHead>
              <TableHead sortable :sorted="sortedBy('last_used')" @sort="toggleSort('last_used')">{{
                $t('repo.settings.caches.last_used')
              }}</TableHead>
              <TableHead class="w-12" />
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="entry in sortedRows" :key="entry.id" data-testid="cache-entry">
              <TableCell>
                <div class="flex items-center gap-2 min-w-0">
                  <span class="font-mono text-sm truncate" :title="entry.key">{{ entry.key }}</span>
                  <Badge
                    v-if="!entry.committed"
                    variant="warning"
                    class="shrink-0"
                    :title="$t('repo.settings.caches.pending_desc')"
                  >
                    {{ $t('repo.settings.caches.pending') }}
                  </Badge>
                </div>
              </TableCell>
              <TableCell>
                <span class="flex items-center gap-1 min-w-0" :title="entry.scope">
                  <Icon :name="scopeIcon(entry.scope)" class="h-4 w-4 shrink-0 text-muted-foreground" />
                  <span class="truncate">{{ parseCacheScope(entry.scope).name }}</span>
                </span>
              </TableCell>
              <TableCell class="text-right whitespace-nowrap">{{ formatCacheSize(entry.size) }}</TableCell>
              <TableCell class="whitespace-nowrap" :title="toLocaleString(new Date(entry.last_used * 1000))">
                {{ timeAgo(entry.last_used * 1000) }}
              </TableCell>
              <TableCell class="text-right">
                <RowActions
                  :name="entry.key"
                  :loading="isDeleting && deletingId === entry.id"
                  :actions="[
                    {
                      label: $t('repo.settings.caches.delete'),
                      icon: 'trash',
                      destructive: true,
                      disabled: isDeleting || isDeletingAll,
                      onSelect: () => (cacheToDelete = entry),
                    },
                  ]"
                />
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </div>

    <!-- Artifacts kept in the same storage -->
    <section
      v-if="caches?.artifacts_enabled && (caches.artifact_entries ?? 0) > 0"
      class="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-md border p-4 text-foreground"
      data-testid="repo-artifacts"
    >
      <div class="space-y-1">
        <h3 class="text-base font-medium">{{ $t('caches.artifacts.title') }}</h3>
        <p class="text-sm text-muted-foreground" data-testid="repo-artifacts-size">
          {{
            $t('repo.settings.caches.artifacts_size', {
              count: caches.artifact_entries,
              size: formatCacheSize(caches.artifact_size ?? 0),
            })
          }}
        </p>
      </div>
      <AlertDialog>
        <AlertDialogTrigger as-child>
          <Button variant="destructive-outline" :disabled="isDeletingArtifacts" data-testid="delete-all-artifacts">
            <Icon v-if="isDeletingArtifacts" name="loading" class="mr-2 h-4 w-4 animate-spin" />
            <Icon v-else name="artifact" class="mr-2 h-4 w-4" />
            {{ $t('caches.artifacts.purge') }}
          </Button>
        </AlertDialogTrigger>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{{ $t('caches.artifacts.purge') }}</AlertDialogTitle>
            <AlertDialogDescription>
              {{ $t('caches.artifacts.purge_confirm', { name: repo.full_name, count: caches.artifact_entries }) }}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              data-testid="confirm-delete-all-artifacts"
              :action="deleteAllArtifacts"
            >
              {{ $t('delete') }}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>

    <AlertDialog :open="!!cacheToDelete" @update:open="(open) => !open && (cacheToDelete = undefined)">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('repo.settings.caches.delete') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('repo.settings.caches.delete_confirm', { key: cacheToDelete?.key }) }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" :action="() => cacheToDelete && deleteCache(cacheToDelete)">
            {{ $t('delete') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </Settings>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import ListSkeleton from '~/components/layout/ListSkeleton.vue';
import type { IconNames } from '~/components/atomic/Icon.types';
import RowActions from '~/components/layout/RowActions.vue';
import Settings from '~/components/layout/Settings.vue';
import { Alert, AlertDescription, AlertTitle } from '~/components/ui/alert';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '~/components/ui/alert-dialog';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow, useTableSort } from '~/components/ui/table';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useDate } from '~/compositions/useDate';
import { requiredInject } from '~/compositions/useInjectProvide';
import { announce } from '~/lib/announce';
import type { BuildCache, RepoCaches } from '~/lib/api/types';
import {
  cacheHitRate,
  cacheRestores,
  cleanupText,
  formatCacheSize,
  formatHitRate,
  parseCacheScope,
} from '~/lib/build-cache';
import type { CacheScopeKind } from '~/lib/build-cache';

const cacheBackendEnv = 'CROW_CACHE_BACKEND';

const scopeIcons: Record<CacheScopeKind, IconNames> = {
  branch: 'branch',
  tag: 'tag',
  'pull-request': 'pull-request',
  other: 'commit',
};

const apiClient = useApiClient();
const i18n = useI18n();
const { timeAgo, toLocaleString } = useDate();

const repo = requiredInject('repo');
const caches = ref<RepoCaches>();
const { sortedRows, sortedBy, toggleSort } = useTableSort(() => caches.value?.entries, {
  key: (entry) => entry.key,
  size: (entry) => entry.size,
  last_used: (entry) => entry.last_used,
});
const deletingId = ref<number>();
const cacheToDelete = ref<BuildCache>();

const restores = computed(() => (caches.value?.usage ? cacheRestores(caches.value.usage) : 0));

const hasEntries = computed(() => !!caches.value?.enabled && caches.value.entries.length > 0);

function scopeIcon(scope: string): IconNames {
  return scopeIcons[parseCacheScope(scope).kind];
}

const loadError = ref<unknown>();

const { doSubmit: loadCaches, isLoading } = useAsyncAction(
  async () => {
    loadError.value = undefined;
    const result = await apiClient.getRepoCaches(repo.value.id);
    caches.value = { ...result, entries: result.entries ?? [] };
  },
  // eslint-disable-next-line promise/prefer-await-to-callbacks -- useAsyncAction API requires callback
  (error) => {
    loadError.value = error;
  },
);

const { doSubmit: deleteCache, isLoading: isDeleting } = useAsyncAction(async (entry: BuildCache) => {
  deletingId.value = entry.id;
  try {
    await apiClient.deleteRepoCache(repo.value.id, entry.id);
    announce(i18n.t('repo.settings.caches.notify_text_deleted'));
    await loadCaches();
  } finally {
    deletingId.value = undefined;
  }
});

const { doSubmit: deleteAllCaches, isLoading: isDeletingAll } = useAsyncAction(async () => {
  await apiClient.deleteRepoCaches(repo.value.id);
  announce(i18n.t('repo.settings.caches.notify_text_all_deleted'));
  await loadCaches();
});

const { doSubmit: deleteAllArtifacts, isLoading: isDeletingArtifacts } = useAsyncAction(async () => {
  const result = await apiClient.deleteRepoArtifacts(repo.value.id);
  announce(cleanupText(result, i18n.t));
  await loadCaches();
});

onMounted(loadCaches);

useCrowTitle(computed(() => [i18n.t('repo.settings.caches.caches'), repo.value.full_name]));
</script>
