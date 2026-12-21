<template>
  <Settings
    :title="$t('notify_webhooks.title')"
    :description="description"
    docs-url="usage/notifications/#notification-webhooks"
  >
    <template v-if="hooks.length > 0" #headerActions>
      <Button size="sm" data-testid="notify-webhook-add" @click="startAdd">
        <Icon name="plus" class="mr-2 size-4" />
        {{ $t('notify_webhooks.add') }}
      </Button>
    </template>
    <PageState
      :loading="loading"
      :error="loadError"
      :empty="hooks.length === 0"
      :error-title="$t('notify_webhooks.load_failed')"
      @retry="load"
    >
      <template #empty>
        <EmptyState icon="ph:webhooks-logo" :title="$t('notify_webhooks.none')">
          <Button size="sm" data-testid="notify-webhook-add" @click="startAdd">{{ $t('notify_webhooks.add') }}</Button>
        </EmptyState>
      </template>
      <div class="rounded-md border">
        <Table stacked>
          <TableHeader>
            <TableRow>
              <TableHead>{{ $t('notify_webhooks.col_name') }}</TableHead>
              <TableHead>{{ $t('notify_webhooks.col_sends') }}</TableHead>
              <TableHead>{{ $t('notify_webhooks.col_last_delivery') }}</TableHead>
              <TableHead
                ><span class="sr-only">{{ $t('notify_webhooks.col_actions') }}</span></TableHead
              >
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="hook in hooks" :key="hook.id" data-testid="notify-webhook-row">
              <TableCell :data-stacked="stackedCellRole('name', 'name')">
                <div class="flex flex-col gap-0.5">
                  <span class="flex items-center gap-2 font-medium">
                    {{ hook.name }}
                    <Badge v-if="!hook.enabled" variant="outline">{{ $t('notify_webhooks.disabled') }}</Badge>
                  </span>
                  <span class="text-sm text-muted-foreground">{{
                    $t('notify_webhooks.format_host', { format: formatLabel(hook.format), host: hook.host })
                  }}</span>
                </div>
              </TableCell>
              <TableCell :data-stacked="stackedCellRole('sends', 'name')">
                <div class="flex flex-col gap-1">
                  <div class="flex flex-wrap gap-1">
                    <Badge v-for="e in hook.events" :key="e" variant="outline">{{ eventLabel(e) }}</Badge>
                  </div>
                  <span class="text-sm text-muted-foreground">{{ coverage(hook) }}</span>
                </div>
              </TableCell>
              <TableCell :data-stacked="stackedCellRole('last_delivery', 'name')">
                <span v-if="!hook.last_delivery" class="text-muted-foreground">{{ $t('notify_webhooks.never') }}</span>
                <div v-else class="flex flex-col gap-0.5" data-testid="notify-webhook-delivery">
                  <span class="flex items-center gap-2">
                    <Icon
                      :name="hook.last_error ? 'ph:x-circle' : 'ph:check-circle'"
                      class="size-4"
                      :class="hook.last_error ? 'text-destructive' : 'text-success'"
                    />
                    {{ date.timeAgo(hook.last_delivery * 1000) }}
                  </span>
                  <span v-if="hook.last_error" class="text-sm break-words text-destructive">{{ hook.last_error }}</span>
                </div>
              </TableCell>
              <TableCell class="text-right" :data-stacked="stackedCellRole('actions', 'name')">
                <RowActions
                  :name="hook.name"
                  :actions="[
                    {
                      label: $t('notify_webhooks.send_test'),
                      icon: 'ph:paper-plane-tilt',
                      onSelect: () => sendTest(hook),
                    },
                    { label: $t('edit'), icon: 'edit', onSelect: () => startEdit(hook) },
                    {
                      label: $t('delete'),
                      icon: 'trash',
                      destructive: true,
                      onSelect: () => (confirmDelete = hook),
                    },
                  ]"
                />
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </PageState>

    <Dialog :open="dialog !== null" @update:open="(o) => !o && (dialog = null)">
      <DialogContent class="max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>
            {{ dialog === 'add' ? $t('notify_webhooks.add_title') : $t('notify_webhooks.edit_title') }}
          </DialogTitle>
          <DialogDescription>{{ $t('notify_webhooks.dialog_desc') }}</DialogDescription>
        </DialogHeader>
        <form class="flex flex-col gap-4" @submit.prevent="save()">
          <div class="flex flex-col gap-2">
            <Label for="notify-webhook-name">{{ $t('notify_webhooks.name') }}</Label>
            <Input
              id="notify-webhook-name"
              v-model="form.name"
              maxlength="255"
              :placeholder="$t('notify_webhooks.name_placeholder')"
              data-testid="notify-webhook-name"
            />
          </div>

          <div class="flex flex-col gap-2">
            <Label for="notify-webhook-format">{{ $t('notify_webhooks.format') }}</Label>
            <Select v-model="form.format">
              <SelectTrigger id="notify-webhook-format" class="w-full" data-testid="notify-webhook-format">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="f in formats" :key="f.value" :value="f.value">{{ f.label }}</SelectItem>
              </SelectContent>
            </Select>
            <p class="text-sm text-muted-foreground">{{ currentFormat.hint }}</p>
          </div>

          <div class="flex flex-col gap-2">
            <Label for="notify-webhook-url">{{ $t('notify_webhooks.url') }}</Label>
            <Input
              id="notify-webhook-url"
              v-model="form.url"
              type="password"
              autocomplete="off"
              :placeholder="
                editing ? $t('notify_webhooks.url_keep', { host: editing.host }) : currentFormat.placeholder
              "
              data-testid="notify-webhook-url"
            />
            <p class="text-sm text-muted-foreground">{{ $t('notify_webhooks.url_hint') }}</p>
          </div>

          <div v-if="form.format === 'crow'" class="flex flex-col gap-2">
            <Label for="notify-webhook-secret">{{ $t('notify_webhooks.secret') }}</Label>
            <Input
              id="notify-webhook-secret"
              v-model="form.secret"
              type="password"
              autocomplete="off"
              :placeholder="editing?.has_secret ? $t('notify_webhooks.secret_keep') : ''"
              :disabled="removeSecret"
              data-testid="notify-webhook-secret"
            />
            <div v-if="editing?.has_secret" class="flex items-center gap-2">
              <Checkbox
                id="notify-webhook-remove-secret"
                :checked="removeSecret"
                @update:checked="(v) => (removeSecret = v === true)"
              />
              <Label for="notify-webhook-remove-secret" class="font-normal">
                {{ $t('notify_webhooks.secret_remove') }}
              </Label>
            </div>
            <p class="text-sm text-muted-foreground">{{ $t('notify_webhooks.secret_hint') }}</p>
          </div>

          <fieldset class="flex flex-col gap-2">
            <legend class="mb-2 text-sm font-medium">{{ $t('notify_webhooks.send_when') }}</legend>
            <div v-for="ev in events" :key="ev.value" class="flex items-center gap-3">
              <Checkbox
                :id="`notify-webhook-event-${ev.value}`"
                :checked="form.events.includes(ev.value)"
                :data-testid="`notify-webhook-event-${ev.value}`"
                @update:checked="(v) => toggleEvent(ev.value, v === true)"
              />
              <Label :for="`notify-webhook-event-${ev.value}`" class="font-normal">{{ ev.label }}</Label>
            </div>
            <p v-if="form.events.length === 0" class="text-sm text-destructive">
              {{ $t('notify_webhooks.events_required') }}
            </p>
            <p
              v-else-if="coversPullRequests"
              class="text-sm text-muted-foreground"
              data-testid="notify-webhook-pull-hint"
            >
              {{
                onlyPullRequests ? $t('notify_webhooks.pull_request_events') : $t('notify_webhooks.pull_request_mixed')
              }}
            </p>
          </fieldset>

          <fieldset class="flex flex-col gap-2">
            <legend class="mb-2 text-sm font-medium">{{ $t('notify_webhooks.pipelines') }}</legend>
            <div class="grid grid-cols-2 gap-x-6 gap-y-2 sm:grid-cols-3">
              <div v-for="tr in triggers" :key="tr.value" class="flex items-center gap-3">
                <Checkbox
                  :id="`notify-webhook-trigger-${tr.value}`"
                  :checked="form.triggers.includes(tr.value)"
                  :data-testid="`notify-webhook-trigger-${tr.value}`"
                  @update:checked="(v) => toggleTrigger(tr.value, v === true)"
                />
                <Label :for="`notify-webhook-trigger-${tr.value}`" class="font-normal">{{ tr.label }}</Label>
              </div>
            </div>
            <p class="text-sm text-muted-foreground">{{ $t('notify_webhooks.triggers_hint') }}</p>
            <div v-if="targetLabel" class="mt-2 flex flex-col gap-2">
              <Label for="notify-webhook-target" class="text-muted-foreground">{{ targetLabel }}</Label>
              <Input
                id="notify-webhook-target"
                v-model="form.target"
                maxlength="255"
                :placeholder="$t('notify_webhooks.target_any')"
                data-testid="notify-webhook-target"
              />
            </div>
          </fieldset>

          <div class="flex items-center gap-3">
            <Switch id="notify-webhook-enabled" v-model="form.enabled" />
            <Label for="notify-webhook-enabled" class="font-normal">{{ $t('notify_webhooks.enabled') }}</Label>
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" @click="dialog = null">{{ $t('cancel') }}</Button>
            <Button type="submit" :disabled="!canSave || isSaving" data-testid="notify-webhook-save">
              <Icon v-if="isSaving" name="spinner" class="mr-2 size-4 animate-spin" />
              {{ dialog === 'add' ? $t('notify_webhooks.add') : $t('save') }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <AlertDialog :open="confirmDelete !== null" @update:open="(o) => !o && (confirmDelete = null)">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('notify_webhooks.delete_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ confirmDelete ? $t('notify_webhooks.delete_confirm', { name: confirmDelete.name }) : '' }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <Button variant="destructive" :disabled="isDeleting" @click="doDelete()">
            <Icon v-if="isDeleting" name="spinner" class="mr-2 size-4 animate-spin" />
            {{ $t('delete') }}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </Settings>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import PageState from '~/components/layout/PageState.vue';
import RowActions from '~/components/layout/RowActions.vue';
import Settings from '~/components/layout/Settings.vue';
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
import { Checkbox } from '~/components/ui/checkbox';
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
import { Switch } from '~/components/ui/switch';
import { stackedCellRole, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '~/components/ui/table';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useDate } from '~/compositions/useDate';
import useNotifications from '~/compositions/useNotifications';
import type {
  NotificationEvent,
  NotifyWebhook,
  NotifyWebhookFormat,
  NotifyWebhookPatch,
  NotifyWebhookScope,
} from '~/lib/api/types';

const props = defineProps<{ scope: NotifyWebhookScope }>();

const { t } = useI18n();
const apiClient = useApiClient();
const { notify } = useNotifications();
const date = useDate();

interface Form {
  name: string;
  url: string;
  secret: string;
  format: NotifyWebhookFormat;
  events: NotificationEvent[];
  triggers: string[];
  target: string;
  enabled: boolean;
}

const description = computed(() =>
  props.scope.type === 'repo' ? t('notify_webhooks.desc_repo') : t('notify_webhooks.desc_org'),
);

const formats = computed<{ value: NotifyWebhookFormat; label: string; hint: string; placeholder: string }[]>(() => [
  {
    value: 'discord',
    label: 'Discord',
    hint: t('notify_webhooks.formats.discord'),
    placeholder: 'https://discord.com/api/webhooks/…',
  },
  {
    value: 'slack',
    label: t('notify_webhooks.formats.slack_label'),
    hint: t('notify_webhooks.formats.slack'),
    placeholder: 'https://hooks.slack.com/services/…',
  },
  { value: 'ntfy', label: 'ntfy', hint: t('notify_webhooks.formats.ntfy'), placeholder: 'https://ntfy.sh/my-topic' },
  {
    value: 'gotify',
    label: 'Gotify',
    hint: t('notify_webhooks.formats.gotify'),
    placeholder: 'https://gotify.example.com/message?token=…',
  },
  {
    value: 'crow',
    label: t('notify_webhooks.formats.crow_label'),
    hint: t('notify_webhooks.formats.crow'),
    placeholder: 'https://example.com/crow-hook',
  },
]);

const PULL_REQUEST = 'pull_request';

// kind is what a target matches; triggers of one kind share a target
const triggers = computed<{ value: string; label: string; kind?: 'branch' | 'cron' | 'environment' }[]>(() => [
  {
    value: 'push',
    label: t('repo.settings.notifications.events.push.label'),
    kind: 'branch',
  },
  {
    value: PULL_REQUEST,
    label: t('notify_webhooks.trigger_pull_request'),
    kind: 'branch',
  },
  {
    value: 'manual',
    label: t('repo.settings.notifications.events.manual.label'),
    kind: 'branch',
  },
  {
    value: 'cron',
    label: t('repo.settings.notifications.events.cron.label'),
    kind: 'cron',
  },
  {
    value: 'deployment',
    label: t('repo.settings.notifications.events.deployment.label'),
    kind: 'environment',
  },
  { value: 'tag', label: t('repo.settings.notifications.events.tag.label') },
  { value: 'release', label: t('repo.settings.notifications.events.release.label') },
]);

const hooks = ref<NotifyWebhook[]>([]);
const loading = ref(true);
const loadError = ref<unknown>();
const dialog = ref<'add' | 'edit' | null>(null);
const editing = ref<NotifyWebhook | null>(null);
const confirmDelete = ref<NotifyWebhook | null>(null);
const removeSecret = ref(false);
const form = ref<Form>(emptyForm());
const coversPullRequests = computed(() => form.value.triggers.includes(PULL_REQUEST));
const onlyPullRequests = computed(() => form.value.triggers.length === 1 && coversPullRequests.value);

// pull requests keep no broken or fixed state, so they cannot send status changes
const events = computed(() => {
  const all: { value: NotificationEvent; label: string }[] = [
    { value: 'failure', label: t('repo.watch.event_failure') },
    { value: 'success', label: t('repo.watch.event_success') },
    { value: 'status_change', label: t('repo.watch.event_status_change') },
  ];
  return onlyPullRequests.value ? all.filter((ev) => ev.value !== 'status_change') : all;
});

// the label of the target field, or empty when the triggers share no target
const targetLabel = computed(() => {
  const kinds = new Set(form.value.triggers.map((v) => triggers.value.find((tr) => tr.value === v)?.kind));
  if (kinds.size !== 1) return '';
  switch ([...kinds][0]) {
    case 'branch':
      if (onlyPullRequests.value) return t('notify_webhooks.target_branch');
      return coversPullRequests.value
        ? t('notify_webhooks.target_branch_mixed')
        : t('repo.settings.notifications.events.push.target');
    case 'cron':
      return t('repo.settings.notifications.events.cron.target');
    case 'environment':
      return t('repo.settings.notifications.events.deployment.target');
    default:
      return '';
  }
});
const currentFormat = computed(() => formats.value.find((f) => f.value === form.value.format) ?? formats.value[0]);
const canSave = computed(
  () =>
    form.value.name.trim() !== '' &&
    form.value.events.length > 0 &&
    (dialog.value === 'edit' || form.value.url.trim() !== ''),
);

function emptyForm(): Form {
  return {
    name: '',
    url: '',
    secret: '',
    format: 'discord',
    events: ['failure'],
    triggers: [],
    target: '',
    enabled: true,
  };
}

function formatLabel(format: NotifyWebhookFormat): string {
  return formats.value.find((f) => f.value === format)?.label ?? format;
}

function eventLabel(event: NotificationEvent): string {
  switch (event) {
    case 'failure':
      return t('notify_webhooks.event_badge.failure');
    case 'success':
      return t('notify_webhooks.event_badge.success');
    default:
      return t('notify_webhooks.event_badge.status_change');
  }
}

function coverage(hook: NotifyWebhook): string {
  if (hook.trigger_events.length === 0) return t('notify_webhooks.covers_all');
  const label = hook.trigger_events
    .map((v) => triggers.value.find((tr) => tr.value === v)?.label ?? v)
    .join(t('notify_webhooks.list_separator'));
  return hook.target ? t('notify_webhooks.trigger_target', { trigger: label, target: hook.target }) : label;
}

function toggleEvent(event: NotificationEvent, on: boolean) {
  form.value.events = on ? [...new Set([...form.value.events, event])] : form.value.events.filter((e) => e !== event);
}

function toggleTrigger(trigger: string, on: boolean) {
  const order = triggers.value.map((tr) => tr.value);
  const next = on ? [...new Set([...form.value.triggers, trigger])] : form.value.triggers.filter((v) => v !== trigger);
  form.value.triggers = next.toSorted((a, b) => order.indexOf(a) - order.indexOf(b));
  if (onlyPullRequests.value) form.value.events = form.value.events.filter((e) => e !== 'status_change');
}

function startAdd() {
  form.value = emptyForm();
  editing.value = null;
  removeSecret.value = false;
  dialog.value = 'add';
}

function startEdit(hook: NotifyWebhook) {
  form.value = {
    name: hook.name,
    url: '',
    secret: '',
    format: hook.format,
    events: [...hook.events],
    triggers: [...hook.trigger_events],
    target: hook.target,
    enabled: hook.enabled,
  };
  editing.value = hook;
  removeSecret.value = false;
  dialog.value = 'edit';
}

function failed(error: unknown) {
  notify({
    title: t('notify_webhooks.save_failed'),
    text: error instanceof Error ? error.message : undefined,
    type: 'error',
  });
}

async function load() {
  loading.value = true;
  loadError.value = undefined;
  try {
    hooks.value = await apiClient.getNotifyWebhooks(props.scope);
  } catch (error) {
    loadError.value = error;
  } finally {
    loading.value = false;
  }
}

const { doSubmit: save, isLoading: isSaving } = useAsyncAction(async () => {
  if (!canSave.value) return;
  const f = form.value;
  const target = targetLabel.value ? f.target.trim() : '';
  if (dialog.value === 'edit' && editing.value) {
    const patch: NotifyWebhookPatch = {
      name: f.name.trim(),
      format: f.format,
      events: f.events,
      trigger_events: f.triggers,
      target,
      enabled: f.enabled,
    };
    if (f.url.trim() !== '') patch.url = f.url.trim();
    if (removeSecret.value) patch.secret = '';
    else if (f.secret !== '') patch.secret = f.secret;
    await apiClient.updateNotifyWebhook(props.scope, editing.value.id, patch);
  } else {
    await apiClient.createNotifyWebhook(props.scope, {
      name: f.name.trim(),
      url: f.url.trim(),
      secret: f.format === 'crow' && f.secret !== '' ? f.secret : undefined,
      format: f.format,
      events: f.events,
      trigger_events: f.triggers,
      target,
      enabled: f.enabled,
    });
  }
  dialog.value = null;
  notify({ title: t('notify_webhooks.saved'), type: 'success' });
  await load();
}, failed);

const { doSubmit: doDelete, isLoading: isDeleting } = useAsyncAction(async () => {
  if (!confirmDelete.value) return;
  await apiClient.deleteNotifyWebhook(props.scope, confirmDelete.value.id);
  confirmDelete.value = null;
  notify({ title: t('notify_webhooks.deleted'), type: 'success' });
  await load();
}, failed);

const { doSubmit: sendTest } = useAsyncAction(async (hook: NotifyWebhook) => {
  notify({ title: t('notify_webhooks.testing', { name: hook.name }), type: 'info' });
  const result = await apiClient.testNotifyWebhook(props.scope, hook.id);
  if (result.error) {
    notify({ title: t('notify_webhooks.test_failed'), text: result.error, type: 'error' });
  } else {
    notify({ title: t('notify_webhooks.test_sent'), type: 'success' });
  }
  await load();
}, failed);

onMounted(load);
</script>
