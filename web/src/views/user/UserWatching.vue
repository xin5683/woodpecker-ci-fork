<template>
  <Scaffold :description="$t('user.watching.description')">
    <template #title>{{ $t('user.watching.title') }}</template>

    <div class="space-y-4">
      <PageState
        v-if="!(items.length > 0 && !loadError)"
        :loading="loading"
        :error="loadError"
        :empty="items.length === 0"
        :error-title="$t('user.watching.load_failed')"
        @retry="reload"
      >
        <template #empty>
          <EmptyState icon="ph:bell" :title="$t('user.watching.none')" :description="$t('user.watching.none_desc')">
            <Button as-child size="sm">
              <router-link :to="{ name: 'repos' }">{{ $t('user.watching.browse_repos') }}</router-link>
            </Button>
          </EmptyState>
        </template>
      </PageState>

      <Tabs v-if="items.length > 0" v-model="activeTab" class="w-full">
        <TabsList class="mb-4">
          <TabsTrigger value="failing" class="gap-2">
            {{ $t('user.watching.failing') }}
            <Badge v-if="failing.length > 0" variant="destructive" class="ml-1">{{ failing.length }}</Badge>
          </TabsTrigger>
          <TabsTrigger value="all" class="gap-2">
            {{ $t('user.watching.all') }}
            <Badge v-if="items.length > 0" variant="secondary" class="ml-1">{{ items.length }}</Badge>
          </TabsTrigger>
        </TabsList>

        <TabsContent value="failing" class="space-y-6">
          <EmptyState v-if="failing.length === 0" icon="status-success" :title="$t('user.watching.none_failing')" />
          <template v-for="group in groups" :key="group.key">
            <section v-if="group.items.length > 0" class="space-y-2">
              <div class="flex items-center justify-between">
                <h3 class="heading-group">{{ group.title }}</h3>
                <Button
                  v-if="group.key === 'unread'"
                  variant="outline"
                  size="sm"
                  :disabled="isMarkingAll"
                  @click="markAll()"
                >
                  <Icon v-if="isMarkingAll" name="spinner" class="size-4 animate-spin mr-2" />
                  {{ $t('navbar.watches.mark_all_read') }}
                </Button>
              </div>
              <div
                v-for="item in group.items"
                :key="item.watch.id"
                class="flex items-center justify-between gap-4 rounded-md border p-3"
                :class="item.unread ? '' : 'opacity-70'"
                data-testid="watching-failing-row"
              >
                <div class="flex min-w-0 flex-col gap-1">
                  <span class="truncate text-sm font-medium">{{ item.repo_full_name }}</span>
                  <span class="flex flex-wrap gap-x-2 text-xs text-muted-foreground">
                    <span>{{ watchLabel(item.watch.event, item.watch.target) }}</span>
                    <template v-if="item.latest_pipeline">
                      <router-link
                        :to="{
                          name: 'repo-pipeline',
                          params: { repoId: item.watch.repo_id, pipelineId: item.latest_pipeline.number },
                        }"
                        class="underline"
                      >
                        {{ `#${item.latest_pipeline.number}` }}
                      </router-link>
                      <span>{{ timeAgo((item.latest_pipeline.finished || item.latest_pipeline.created) * 1000) }}</span>
                    </template>
                  </span>
                  <span class="truncate text-xs text-destructive">
                    {{ failedNames(item, $t('user.watching.config_error')) }}
                  </span>
                  <div class="flex gap-1">
                    <Badge v-for="c in channels(item)" :key="c" variant="outline">{{ c }}</Badge>
                  </div>
                </div>
                <RowActions
                  class="shrink-0"
                  :name="item.repo_full_name"
                  :inline="
                    item.unread
                      ? {
                          label: $t('user.watching.mark_read'),
                          icon: 'ph:check',
                          loading: busy.has(item.watch.id),
                          onSelect: () => markRead(item.watch.id),
                        }
                      : undefined
                  "
                  :actions="[
                    {
                      label: $t('user.watching.unwatch'),
                      icon: 'ph:eye-slash',
                      destructive: true,
                      onSelect: () => (confirmUnwatch = item),
                    },
                  ]"
                />
              </div>
            </section>
          </template>
        </TabsContent>

        <TabsContent value="all">
          <div class="rounded-md border">
            <Table stacked>
              <TableHeader>
                <TableRow>
                  <TableHead sortable :sorted="sortedBy('watch')" @sort="toggleSort('watch')">{{
                    $t('user.watching.col_watch')
                  }}</TableHead>
                  <TableHead sortable :sorted="sortedBy('repo')" @sort="toggleSort('repo')">{{
                    $t('user.watching.col_repo')
                  }}</TableHead>
                  <TableHead>{{ $t('user.watching.col_channels') }}</TableHead>
                  <TableHead sortable :sorted="sortedBy('last_run')" @sort="toggleSort('last_run')">{{
                    $t('user.watching.col_last_run')
                  }}</TableHead>
                  <TableHead
                    ><span class="sr-only">{{ $t('user.watching.col_actions') }}</span></TableHead
                  >
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow v-for="item in sortedRows" :key="item.watch.id" data-testid="watching-all-row">
                  <TableCell :data-stacked="stackedCellRole('watch', 'watch')">
                    {{ watchLabel(item.watch.event, item.watch.target) }}
                  </TableCell>
                  <TableCell :data-stacked="stackedCellRole('repo', 'watch')">{{ item.repo_full_name }}</TableCell>
                  <TableCell :data-stacked="stackedCellRole('channels', 'watch')">
                    <div class="flex gap-1">
                      <Badge v-for="c in channels(item)" :key="c" variant="outline">{{ c }}</Badge>
                    </div>
                  </TableCell>
                  <TableCell :data-stacked="stackedCellRole('last_run', 'watch')">
                    <router-link
                      v-if="item.latest_pipeline"
                      :to="{
                        name: 'repo-pipeline',
                        params: { repoId: item.watch.repo_id, pipelineId: item.latest_pipeline.number },
                      }"
                      class="flex items-center gap-2"
                    >
                      <PipelineStatusIcon :status="item.latest_pipeline.status" size="1.1rem" />
                      {{ `#${item.latest_pipeline.number}` }}
                    </router-link>
                    <span v-else class="text-muted-foreground">{{ $t('user.watching.no_runs') }}</span>
                  </TableCell>
                  <TableCell class="text-right" :data-stacked="stackedCellRole('actions', 'watch')">
                    <RowActions
                      :name="`${item.repo_full_name}: ${watchLabel(item.watch.event, item.watch.target)}`"
                      :actions="[
                        { label: $t('edit'), icon: 'edit', onSelect: () => startEdit(item) },
                        {
                          label: $t('user.watching.unwatch'),
                          icon: 'ph:eye-slash',
                          destructive: true,
                          onSelect: () => (confirmUnwatch = item),
                        },
                      ]"
                    />
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
        </TabsContent>
      </Tabs>
    </div>

    <Dialog :open="editing !== null" @update:open="(o) => !o && (editing = null)">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{{ $t('user.watching.edit_title') }}</DialogTitle>
        </DialogHeader>
        <WatchSettingsFields v-if="editing" v-model="editSettings" @valid="editValid = $event" />
        <DialogFooter>
          <Button variant="outline" @click="editing = null">{{ $t('cancel') }}</Button>
          <Button :disabled="!editValid || isSaving" @click="save()">
            <Icon v-if="isSaving" name="spinner" class="size-4 animate-spin mr-2" />
            {{ $t('save') }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <AlertDialog :open="confirmUnwatch !== null" @update:open="(o) => !o && (confirmUnwatch = null)">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('user.watching.unwatch_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{
              confirmUnwatch
                ? $t('user.watching.unwatch_confirm', {
                    label: watchLabel(confirmUnwatch.watch.event, confirmUnwatch.watch.target),
                    repo: confirmUnwatch.repo_full_name,
                  })
                : ''
            }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <Button variant="destructive" :disabled="isUnwatching" @click="doUnwatch()">
            <Icon v-if="isUnwatching" name="spinner" class="size-4 animate-spin mr-2" />
            {{ $t('user.watching.unwatch') }}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </Scaffold>
</template>

<script lang="ts" setup>
import { computed, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import PageState from '~/components/layout/PageState.vue';
import RowActions from '~/components/layout/RowActions.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog';
import {
  stackedCellRole,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  useTableSort,
} from '~/components/ui/table';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '~/components/ui/tabs';
import WatchSettingsFields from '~/components/watch/WatchSettingsFields.vue';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useAsyncData } from '~/compositions/useAsyncData';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useDate } from '~/compositions/useDate';
import useNotifications from '~/compositions/useNotifications';
import { useWatches } from '~/compositions/useWatches';
import type { WatchOverviewItem, WatchSettings } from '~/lib/api/types';
import { failedNames } from '~/lib/watchDisplay';
import { watchLabel } from '~/lib/watchKey';

const { t } = useI18n();
const { timeAgo } = useDate();
const { notify } = useNotifications();
const apiClient = useApiClient();
const { items, failing, loading, load, markRead: doMarkRead, markAllRead, unwatch } = useWatches();
const { sortedRows, sortedBy, toggleSort } = useTableSort(items, {
  watch: (item) => watchLabel(item.watch.event, item.watch.target),
  repo: (item) => item.repo_full_name,
  last_run: (item) => item.latest_pipeline?.number,
});

const activeTab = ref('failing');
const busy = reactive(new Set<number>());
const confirmUnwatch = ref<WatchOverviewItem | null>(null);
const editing = ref<WatchOverviewItem | null>(null);
const editSettings = ref<WatchSettings>({ in_app: true, email: false, email_events: ['failure'] });
const editValid = ref(true);

const groups = computed(() => [
  { key: 'unread', title: t('user.watching.unread'), items: failing.value.filter((i) => i.unread) },
  { key: 'read', title: t('user.watching.read'), items: failing.value.filter((i) => !i.unread) },
]);

function channels(item: WatchOverviewItem): string[] {
  const out: string[] = [];
  if (item.watch.in_app) out.push(t('user.watching.channel_in_app'));
  if (item.watch.email) out.push(t('user.watching.channel_email'));
  return out;
}

async function markRead(id: number) {
  busy.add(id);
  try {
    await doMarkRead(id);
  } catch (error) {
    console.error(error);
    notify({ title: t('user.watching.action_failed'), type: 'error' });
  } finally {
    busy.delete(id);
  }
}

const { doSubmit: markAll, isLoading: isMarkingAll } = useAsyncAction(markAllRead, () =>
  notify({ title: t('user.watching.action_failed'), type: 'error' }),
);

const { doSubmit: doUnwatch, isLoading: isUnwatching } = useAsyncAction(
  async () => {
    if (!confirmUnwatch.value) return;
    await unwatch(confirmUnwatch.value.watch.id);
    confirmUnwatch.value = null;
  },
  () => notify({ title: t('user.watching.action_failed'), type: 'error' }),
);

function startEdit(item: WatchOverviewItem) {
  editSettings.value = {
    in_app: item.watch.in_app,
    email: item.watch.email,
    email_events: [...(item.watch.email_events ?? [])],
  };
  editing.value = item;
}

const { doSubmit: save, isLoading: isSaving } = useAsyncAction(
  async () => {
    if (!editing.value) return;
    const updated = await apiClient.updateWatch(editing.value.watch.id, editSettings.value);
    items.value = items.value.map((i) => (i.watch.id === updated.id ? { ...i, watch: updated } : i));
    editing.value = null;
    // Failing and unread depend on the in-app channel, so refetch the overview.
    await load();
  },
  () => notify({ title: t('user.watching.action_failed'), type: 'error' }),
);

const { error: loadError, reload } = useAsyncData(load);

useCrowTitle(computed(() => [t('user.watching.title')]));
</script>
