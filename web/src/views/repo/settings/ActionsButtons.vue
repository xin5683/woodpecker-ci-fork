<template>
  <div class="space-y-8">
    <SettingsSection :title="$t('repo.settings.actions.forge_webhook')">
      <div class="space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="min-w-0 flex-1 basis-64 text-sm text-muted-foreground">
            {{ $t('repo.settings.actions.repair.desc') }}
          </p>
          <Button variant="outline" :disabled="isRepairingRepo" @click="repairRepo">
            <Icon v-if="isRepairingRepo" name="spinner" class="mr-0 h-4 w-4 animate-spin" />
            <Icon v-else name="ph:arrow-counter-clockwise" class="mr-0 h-4 w-4" />
            {{ $t('repo.settings.actions.repair.repair') }}
          </Button>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="min-w-0 flex-1 basis-64 text-sm text-muted-foreground">
            {{ $t('repo.settings.actions.rotate_webhook_secret.desc') }}
          </p>
          <AlertDialog v-model:open="showRotateDialog">
            <AlertDialogTrigger as-child>
              <Button variant="outline" :disabled="isRotatingWebhookSecret">
                <Icon v-if="isRotatingWebhookSecret" name="spinner" class="mr-0 h-4 w-4 animate-spin" />
                <Icon v-else name="ph:key" class="mr-0 h-4 w-4" />
                {{ $t('repo.settings.actions.rotate_webhook_secret.rotate') }}
              </Button>
            </AlertDialogTrigger>
            <AlertDialogContent data-testid="repo-rotate-webhook-dialog">
              <AlertDialogHeader>
                <AlertDialogTitle class="wrap-anywhere">
                  {{ $t('repo.settings.actions.rotate_webhook_secret.confirm_title', { name: repo.full_name }) }}
                </AlertDialogTitle>
                <AlertDialogDescription>
                  {{ $t('repo.settings.actions.rotate_webhook_secret.confirm_desc') }}
                </AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
                <AlertDialogAction data-testid="repo-rotate-webhook-confirm" :action="rotateWebhookSecret">
                  {{ $t('repo.settings.actions.rotate_webhook_secret.rotate') }}
                </AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
        </div>
      </div>
    </SettingsSection>

    <SettingsSection :title="$t('repo.settings.actions.danger_zone')">
      <div data-testid="danger-zone" class="divide-y divide-destructive/30 rounded-md border border-destructive/40">
        <div class="flex flex-wrap items-center justify-between gap-3 p-4">
          <p class="min-w-0 flex-1 basis-64 text-sm text-muted-foreground">
            {{ isActive ? $t('repo.settings.actions.disable.desc') : $t('repo.settings.actions.enable.desc') }}
          </p>
          <Button v-if="isActive" variant="outline" :disabled="isDeactivatingRepo" @click="deactivateRepo">
            <Icon v-if="isDeactivatingRepo" name="spinner" class="mr-0 h-4 w-4 animate-spin" />
            <Icon v-else name="turn-off" class="mr-0 h-4 w-4" />
            {{ $t('repo.settings.actions.disable.disable') }}
          </Button>
          <Button v-else variant="outline" :disabled="isActivatingRepo" @click="activateRepo">
            <Icon v-if="isActivatingRepo" name="spinner" class="mr-0 h-4 w-4 animate-spin" />
            <Icon v-else name="turn-off" class="mr-0 h-4 w-4" />
            {{ $t('repo.settings.actions.enable.enable') }}
          </Button>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-3 p-4">
          <p class="min-w-0 flex-1 basis-64 text-sm text-muted-foreground">
            {{ $t('repo.settings.actions.delete.desc') }}
          </p>
          <AlertDialog v-model:open="showDeleteDialog">
            <AlertDialogTrigger as-child>
              <Button variant="destructive-outline" :disabled="isDeletingRepo">
                <Icon v-if="isDeletingRepo" name="spinner" class="mr-0 h-4 w-4 animate-spin" />
                <Icon v-else name="trash" class="mr-0 h-4 w-4" />
                {{ $t('repo.settings.actions.delete.delete') }}
              </Button>
            </AlertDialogTrigger>
            <AlertDialogContent data-testid="repo-delete-dialog" @open-auto-focus="focusDeleteConfirmation">
              <AlertDialogHeader>
                <AlertDialogTitle class="wrap-anywhere">
                  {{ $t('repo.settings.actions.delete.confirm_title', { name: repo.full_name }) }}
                </AlertDialogTitle>
                <AlertDialogDescription>
                  {{ $t('repo.settings.actions.delete.confirm_loss') }}
                </AlertDialogDescription>
              </AlertDialogHeader>
              <div class="grid gap-2">
                <Label for="repo-delete-confirmation" class="block wrap-anywhere leading-snug">
                  <i18n-t keypath="repo.settings.actions.delete.confirm_prompt" tag="span">
                    <template #name>
                      <code class="font-mono font-semibold">{{ repo.full_name }}</code>
                    </template>
                  </i18n-t>
                </Label>
                <Input
                  id="repo-delete-confirmation"
                  ref="deleteConfirmationInput"
                  v-model="deleteConfirmation"
                  data-testid="repo-delete-confirmation"
                  autocomplete="off"
                  autocapitalize="off"
                  spellcheck="false"
                  class="font-mono"
                />
              </div>
              <AlertDialogFooter>
                <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
                <AlertDialogAction
                  variant="destructive"
                  data-testid="repo-delete-confirm"
                  :disabled="!deleteConfirmed"
                  :action="deleteRepoAction"
                >
                  {{ $t('repo.settings.actions.delete.delete') }}
                </AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
        </div>
      </div>
    </SettingsSection>
  </div>
</template>

<script lang="ts" setup>
import type { ComponentPublicInstance } from 'vue';
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import Icon from '~/components/atomic/Icon.vue';
import SettingsSection from '~/components/layout/SettingsSection.vue';
import { Button } from '~/components/ui/button';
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
import { Input } from '~/components/ui/input';
import { Label } from '~/components/ui/label';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { requiredInject } from '~/compositions/useInjectProvide';
import { suppress404Errors } from '~/compositions/useNotificationControl';
import useNotifications from '~/compositions/useNotifications';
import { announce } from '~/lib/announce';
import { useRepoStore } from '~/store/repos';

const apiClient = useApiClient();
const router = useRouter();
const notifications = useNotifications();
const i18n = useI18n();
const repoStore = useRepoStore();

const repo = requiredInject('repo');
const showDeleteDialog = ref(false);
const showRotateDialog = ref(false);
const deleteConfirmation = ref('');
const deleteConfirmationInput = ref<ComponentPublicInstance | null>(null);
const deleteConfirmed = computed(() => deleteConfirmation.value === repo.value.full_name);

watch(showDeleteDialog, () => {
  deleteConfirmation.value = '';
});

// The dialog focuses its cancel button on the next tick, so this has to come after that.
function focusDeleteConfirmation() {
  setTimeout(() => (deleteConfirmationInput.value?.$el as HTMLInputElement | undefined)?.focus());
}

const { doSubmit: repairRepo, isLoading: isRepairingRepo } = useAsyncAction(async () => {
  await apiClient.repairRepo(repo.value.id);
  notifications.notify({ title: i18n.t('repo.settings.actions.repair.notify_text_success'), type: 'success' });
});

const { doSubmit: rotateWebhookSecret, isLoading: isRotatingWebhookSecret } = useAsyncAction(async () => {
  await apiClient.rotateRepoWebhookSecret(repo.value.id);
  notifications.notify({
    title: i18n.t('repo.settings.actions.rotate_webhook_secret.notify_text_success'),
    type: 'success',
  });
});

const { doSubmit: deleteRepoAction, isLoading: isDeletingRepo } = useAsyncAction(async () => {
  // Suppress 404 errors that may occur from background fetches after deletion
  suppress404Errors(3000);
  await apiClient.deleteRepo(repo.value.id);
  repoStore.setRepoActive(repo.value, false);
  notifications.notify({ title: i18n.t('repo.settings.actions.delete.notify_text_success'), type: 'success' });
  await router.replace({ name: 'repos' });
});

const { doSubmit: activateRepo, isLoading: isActivatingRepo } = useAsyncAction(async () => {
  const activatedRepo = await apiClient.activateRepo(repo.value.forge_remote_id, repo.value.forge_id);
  repoStore.setRepoActive(activatedRepo, true);
  announce(i18n.t('repo.settings.actions.enable.notify_text_success'));
});

const { doSubmit: deactivateRepo, isLoading: isDeactivatingRepo } = useAsyncAction(async () => {
  // Suppress 404 errors that may occur from background fetches after deactivation
  suppress404Errors(3000);
  await apiClient.deleteRepo(repo.value.id, false);
  repoStore.setRepoActive(repo.value, false);
  notifications.notify({ title: i18n.t('repo.settings.actions.disable.notify_text_success'), type: 'success' });
  await router.replace({ name: 'repos' });
});

const isActive = computed(() => repo?.value.active);
</script>
