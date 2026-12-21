<template>
  <Settings
    :title="$t('repo.settings.notifications.notifications')"
    :description="$t('repo.settings.notifications.note')"
  >
    <template v-if="items.length > 0" #headerActions>
      <Button size="sm" @click="startAdd">
        <Icon name="plus" class="mr-2 size-4" />
        {{ $t('repo.settings.notifications.add') }}
      </Button>
    </template>
    <div class="flex flex-col gap-4">
      <PageState
        :loading="loading"
        :error="loadError"
        :empty="items.length === 0"
        :error-title="$t('repo.settings.notifications.load_failed')"
        @retry="loadWatches"
      >
        <template #empty>
          <EmptyState icon="ph:bell" :title="$t('repo.settings.notifications.none')">
            <Button size="sm" @click="startAdd">{{ $t('repo.settings.notifications.add') }}</Button>
          </EmptyState>
        </template>
        <div class="rounded-md border">
          <Table stacked>
            <TableHeader>
              <TableRow>
                <TableHead sortable :sorted="sortedBy('watch')" @sort="toggleSort('watch')">{{
                  $t('repo.settings.notifications.col_watch')
                }}</TableHead>
                <TableHead>{{ $t('repo.settings.notifications.col_channels') }}</TableHead>
                <TableHead sortable :sorted="sortedBy('last_run')" @sort="toggleSort('last_run')">{{
                  $t('repo.settings.notifications.col_last_run')
                }}</TableHead>
                <TableHead
                  ><span class="sr-only">{{ $t('repo.settings.notifications.col_actions') }}</span></TableHead
                >
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="item in sortedRows" :key="item.watch.id" data-testid="repo-watch-row">
                <TableCell :data-stacked="stackedCellRole('watch', 'watch')">
                  {{ watchLabel(item.watch.event, item.watch.target) }}
                </TableCell>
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
                  <span v-else class="text-muted-foreground">{{ $t('repo.settings.notifications.no_runs') }}</span>
                </TableCell>
                <TableCell class="text-right" :data-stacked="stackedCellRole('actions', 'watch')">
                  <RowActions
                    :name="watchLabel(item.watch.event, item.watch.target)"
                    :actions="[
                      { label: $t('edit'), icon: 'edit', onSelect: () => startEdit(item) },
                      {
                        label: $t('repo.watch.unwatch'),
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
      </PageState>
    </div>

    <Dialog :open="dialog !== null" @update:open="(o) => !o && (dialog = null)">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {{
              dialog === 'add'
                ? $t('repo.settings.notifications.add_title')
                : $t('repo.settings.notifications.edit_title')
            }}
          </DialogTitle>
          <DialogDescription>
            <template v-if="dialog === 'edit' && editing">
              {{
                $t('repo.settings.notifications.edit_desc', {
                  label: watchLabel(editing.watch.event, editing.watch.target),
                })
              }}
            </template>
            <template v-else>{{ $t('repo.settings.notifications.add_desc') }}</template>
          </DialogDescription>
        </DialogHeader>
        <fieldset v-if="dialog === 'add'" class="flex flex-col gap-2">
          <legend class="mb-2 text-sm font-medium">{{ $t('repo.settings.notifications.what') }}</legend>
          <div class="grid gap-3 sm:grid-cols-[11rem_1fr]">
            <div class="flex flex-col gap-2">
              <Label for="watch-new-event" class="text-muted-foreground">
                {{ $t('repo.settings.notifications.event') }}
              </Label>
              <Select v-model="newEvent" @update:model-value="newTarget = ''">
                <SelectTrigger id="watch-new-event" class="w-full" data-testid="watch-new-event">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="e in watchEvents" :key="e.value" :value="e.value">
                    <Icon :name="e.icon" class="size-4" />
                    {{ e.label }}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div v-if="currentEvent.target" class="flex flex-col gap-2">
              <Label for="watch-new-target" class="text-muted-foreground">{{ currentEvent.target.label }}</Label>
              <Input
                id="watch-new-target"
                v-model="newTarget"
                list="watch-target-suggestions"
                autocomplete="off"
                :placeholder="currentEvent.target.placeholder"
                data-testid="watch-new-target"
              />
              <datalist id="watch-target-suggestions">
                <option v-for="s in targetSuggestions" :key="s" :value="s" />
              </datalist>
            </div>
          </div>
          <p class="text-sm text-muted-foreground" data-testid="watch-new-summary">{{ summary }}</p>
        </fieldset>
        <WatchSettingsFields v-model="settings" @valid="valid = $event" />
        <DialogFooter>
          <Button variant="outline" @click="dialog = null">{{ $t('cancel') }}</Button>
          <Button :disabled="!canSave || isSaving" data-testid="watch-dialog-save" @click="save()">
            <Icon v-if="isSaving" name="spinner" class="size-4 animate-spin mr-2" />
            {{ dialog === 'add' ? $t('repo.watch.watch') : $t('save') }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <AlertDialog :open="confirmUnwatch !== null" @update:open="(o) => !o && (confirmUnwatch = null)">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('repo.settings.notifications.unwatch_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{
              confirmUnwatch
                ? $t('repo.settings.notifications.unwatch_confirm', {
                    label: watchLabel(confirmUnwatch.watch.event, confirmUnwatch.watch.target),
                  })
                : ''
            }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <Button variant="destructive" :disabled="isUnwatching" @click="doUnwatch()">
            <Icon v-if="isUnwatching" name="spinner" class="size-4 animate-spin mr-2" />
            {{ $t('repo.watch.unwatch') }}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </Settings>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import EmptyState from '~/components/layout/EmptyState.vue';
import PageState from '~/components/layout/PageState.vue';
import RowActions from '~/components/layout/RowActions.vue';

import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';
import Settings from '~/components/layout/Settings.vue';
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
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '~/components/ui/dialog';
import { Input } from '~/components/ui/input';
import { Label } from '~/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select';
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
import WatchSettingsFields from '~/components/watch/WatchSettingsFields.vue';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { requiredInject } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import { useWatches } from '~/compositions/useWatches';
import type { WatchOverviewItem, WatchSettings, WatchSuggestion } from '~/lib/api/types';
import { watchLabel } from '~/lib/watchKey';

const { t } = useI18n();

interface WatchEventOption {
  value: string;
  icon: IconNames;
  label: string;
  // Tag and release watches cover every pipeline of the event, so they take no target.
  target?: { label: string; placeholder: string };
  summary: (target: string) => string;
}

const watchEvents = computed<WatchEventOption[]>(() => [
  {
    value: 'push',
    icon: 'branch',
    label: t('repo.settings.notifications.events.push.label'),
    target: {
      label: t('repo.settings.notifications.events.push.target'),
      placeholder: t('repo.settings.notifications.events.push.placeholder'),
    },
    summary: (target) => t('repo.settings.notifications.events.push.summary', { target }),
  },
  {
    value: 'manual',
    icon: 'manual-pipeline',
    label: t('repo.settings.notifications.events.manual.label'),
    target: {
      label: t('repo.settings.notifications.events.manual.target'),
      placeholder: t('repo.settings.notifications.events.manual.placeholder'),
    },
    summary: (target) => t('repo.settings.notifications.events.manual.summary', { target }),
  },
  {
    value: 'cron',
    icon: 'cron',
    label: t('repo.settings.notifications.events.cron.label'),
    target: {
      label: t('repo.settings.notifications.events.cron.target'),
      placeholder: t('repo.settings.notifications.events.cron.placeholder'),
    },
    summary: (target) => t('repo.settings.notifications.events.cron.summary', { target }),
  },
  {
    value: 'deployment',
    icon: 'deployment',
    label: t('repo.settings.notifications.events.deployment.label'),
    target: {
      label: t('repo.settings.notifications.events.deployment.target'),
      placeholder: t('repo.settings.notifications.events.deployment.placeholder'),
    },
    summary: (target) => t('repo.settings.notifications.events.deployment.summary', { target }),
  },
  {
    value: 'tag',
    icon: 'tag',
    label: t('repo.settings.notifications.events.tag.label'),
    summary: () => t('repo.settings.notifications.events.tag.summary'),
  },
  {
    value: 'release',
    icon: 'tag',
    label: t('repo.settings.notifications.events.release.label'),
    summary: () => t('repo.settings.notifications.events.release.summary'),
  },
]);
const apiClient = useApiClient();
const { notify } = useNotifications();
const { load: reloadOverview } = useWatches();
const repo = requiredInject('repo');

const items = ref<WatchOverviewItem[]>([]);
const { sortedRows, sortedBy, toggleSort } = useTableSort(items, {
  watch: (item) => watchLabel(item.watch.event, item.watch.target),
  last_run: (item) => item.latest_pipeline?.number,
});
const loading = ref(true);
const suggestions = ref<WatchSuggestion[]>([]);
const dialog = ref<'add' | 'edit' | null>(null);
const editing = ref<WatchOverviewItem | null>(null);
const confirmUnwatch = ref<WatchOverviewItem | null>(null);
const settings = ref<WatchSettings>(defaults());
const valid = ref(true);
const newEvent = ref('push');
const newTarget = ref('');

const currentEvent = computed(() => watchEvents.value.find((e) => e.value === newEvent.value) ?? watchEvents.value[0]);
const needsTarget = computed(() => currentEvent.value.target !== undefined);
const summary = computed(() => {
  const target = newTarget.value.trim();
  if (needsTarget.value && target === '') return t('repo.settings.notifications.summary_pending');
  return currentEvent.value.summary(target);
});
const targetSuggestions = computed(() => [
  ...new Set(suggestions.value.filter((s) => s.event === newEvent.value).map((s) => s.target)),
]);
const canSave = computed(
  () => valid.value && (dialog.value !== 'add' || !needsTarget.value || newTarget.value.trim() !== ''),
);

function defaults(): WatchSettings {
  return { in_app: true, email: false, email_events: ['failure'] };
}

function channels(item: WatchOverviewItem): string[] {
  const out: string[] = [];
  if (item.watch.in_app) out.push(t('repo.settings.notifications.channel_in_app'));
  if (item.watch.email) out.push(t('repo.settings.notifications.channel_email'));
  return out;
}

function fail() {
  notify({ title: t('repo.watch.action_failed'), type: 'error' });
}

async function refresh() {
  items.value = await apiClient.getRepoWatches(repo.value.id);
  void reloadOverview().catch(console.error);
}

function startAdd() {
  settings.value = defaults();
  newEvent.value = 'push';
  newTarget.value = '';
  editing.value = null;
  dialog.value = 'add';
}

function startEdit(item: WatchOverviewItem) {
  settings.value = {
    in_app: item.watch.in_app,
    email: item.watch.email,
    email_events: [...(item.watch.email_events ?? [])],
  };
  editing.value = item;
  dialog.value = 'edit';
}

const { doSubmit: save, isLoading: isSaving } = useAsyncAction(async () => {
  if (dialog.value === 'edit' && editing.value) {
    await apiClient.updateWatch(editing.value.watch.id, settings.value);
  } else {
    await apiClient.createRepoWatch(repo.value.id, {
      event: newEvent.value,
      target: needsTarget.value ? newTarget.value.trim() : '',
      ...settings.value,
    });
  }
  dialog.value = null;
  await refresh();
}, fail);

useCrowTitle(computed(() => [t('repo.settings.notifications.notifications'), repo.value.full_name]));

const { doSubmit: doUnwatch, isLoading: isUnwatching } = useAsyncAction(async () => {
  if (!confirmUnwatch.value) return;
  await apiClient.deleteWatch(confirmUnwatch.value.watch.id);
  confirmUnwatch.value = null;
  await refresh();
}, fail);

const loadError = ref<unknown>();

async function loadWatches() {
  loading.value = true;
  loadError.value = undefined;
  try {
    await refresh();
    suggestions.value = await apiClient.getRepoWatchSuggestions(repo.value.id);
  } catch (error) {
    loadError.value = error;
  } finally {
    loading.value = false;
  }
}

onMounted(loadWatches);
</script>
