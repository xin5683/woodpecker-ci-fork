<template>
  <Panel>
    <div class="flex flex-col gap-4">
      <div class="flex flex-wrap items-center justify-between gap-x-6 gap-y-4">
        <div class="flex min-w-0 items-center gap-3" data-testid="pipeline-approval-summary">
          <UserAvatar :avatar-url="triggerAvatar" :username="triggeredBy" :forge-id="repo.forge_id" size="md" />
          <div class="min-w-0">
            <p class="text-base font-medium text-foreground">
              {{ $t('repo.pipeline.protected.triggered_by', { author: triggeredBy }) }}
            </p>
            <div class="flex flex-wrap items-center gap-x-3 text-sm text-muted-foreground">
              <span class="inline-flex min-w-0 items-center gap-1" data-testid="pipeline-approval-branch">
                <Icon name="branch" size="0.875rem" class="shrink-0" />
                <span class="truncate font-mono">{{ sourceBranch }}</span>
              </span>
              <span v-if="pipeline.from_fork">{{ $t('repo.pipeline.protected.from_fork') }}</span>
              <router-link
                v-if="changedFileCount > 0"
                :to="{ name: 'repo-pipeline-changed-files' }"
                class="text-foreground underline underline-offset-2 hover:text-primary"
                data-testid="pipeline-approval-files"
              >
                {{ $t('repo.pipeline.protected.changed_files', { count: changedFileCount }, changedFileCount) }}
              </router-link>
            </div>
          </div>
        </div>
        <div v-if="repoPermissions.push" class="flex flex-wrap items-center gap-2">
          <Button
            data-testid="pipeline-approve-once"
            class="relative"
            :disabled="isBusy"
            :aria-busy="isApproving"
            @click="approve"
          >
            <span :class="{ invisible: isApproving }">{{ $t('repo.pipeline.protected.approve_once') }}</span>
            <span v-if="isApproving" class="absolute inset-0 flex items-center justify-center">
              <Icon name="spinner" class="size-5 animate-spin" />
            </span>
          </Button>
          <Button
            data-testid="pipeline-approve-always"
            variant="outline"
            class="relative"
            :disabled="isBusy"
            :aria-busy="isApprovingAlways"
            @click="alwaysConfirmOpen = true"
          >
            <span :class="{ invisible: isApprovingAlways }">{{ $t('repo.pipeline.protected.approve_always') }}</span>
            <span v-if="isApprovingAlways" class="absolute inset-0 flex items-center justify-center">
              <Icon name="spinner" class="size-5 animate-spin" />
            </span>
          </Button>
          <Button
            data-testid="pipeline-decline"
            variant="destructive-outline"
            class="relative"
            :disabled="isBusy"
            :aria-busy="isDeclining"
            @click="declineConfirmOpen = true"
          >
            <span :class="{ invisible: isDeclining }">{{ $t('repo.pipeline.protected.decline') }}</span>
            <span v-if="isDeclining" class="absolute inset-0 flex items-center justify-center">
              <Icon name="spinner" class="size-5 animate-spin" />
            </span>
          </Button>
        </div>
      </div>
      <div class="space-y-1 text-sm text-muted-foreground">
        <p>{{ $t('repo.pipeline.protected.awaits') }}</p>
        <p v-if="repoPermissions.push && showsAlwaysScope" class="max-w-prose">
          {{ $t('repo.pipeline.protected.approve_always_scope') }}
        </p>
      </div>
    </div>

    <AlertDialog v-model:open="alwaysConfirmOpen">
      <AlertDialogContent data-testid="pipeline-approve-always-dialog">
        <AlertDialogHeader>
          <AlertDialogTitle>{{ alwaysConfirmTitle }}</AlertDialogTitle>
          <AlertDialogDescription class="space-y-2">
            <span class="block">{{ alwaysConfirmGrant }}</span>
            <span class="block">{{
              $t('repo.pipeline.protected.always_confirm_revoke', {
                action: $t('repo.pipeline.protected.revoke_always'),
              })
            }}</span>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction data-testid="pipeline-approve-always-confirm" :action="approveAlways">
            {{ $t('repo.pipeline.protected.approve_always') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>

    <AlertDialog v-model:open="declineConfirmOpen">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('repo.pipeline.protected.decline_confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>{{ $t('repo.pipeline.protected.decline_confirm_text') }}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction
            data-testid="pipeline-decline-confirm"
            class="bg-destructive text-white hover:bg-destructive/90"
            :action="decline"
          >
            {{ $t('repo.pipeline.protected.decline') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </Panel>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import Panel from '~/components/layout/Panel.vue';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';
import { Button } from '~/components/ui/button';
import UserAvatar from '~/components/user/UserAvatar.vue';
import useApiClient from '~/compositions/useApiClient';
import { requiredInject } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import usePipeline from '~/compositions/usePipeline';
import { announce } from '~/lib/announce';
import { usePipelineStore } from '~/store/pipelines';
import { pendingDecision } from './pipeline-decision';
import type { PipelineDecision } from './pipeline-decision';

const apiClient = useApiClient();
const notifications = useNotifications();
const i18n = useI18n();
const pipelineStore = usePipelineStore();

const pipeline = requiredInject('pipeline');
const repo = requiredInject('repo');
const repoPermissions = requiredInject('repo-permissions');

const declineConfirmOpen = ref(false);
const alwaysConfirmOpen = ref(false);
// A pull request records its branches as `source:target`; other events only have `branch`.
const sourceBranch = computed(() => pipeline.value.refspec?.split(':')[0] || pipeline.value.branch);
const triggeredBy = computed(() => pipeline.value.sender || pipeline.value.author);
const triggerAvatar = computed(() => (triggeredBy.value === pipeline.value.author ? pipeline.value.author_avatar : ''));
const changedFileCount = computed(() => pipeline.value.changed_files?.length ?? 0);
// The always-approve grant follows the pull request's ref, so it only exists for pull requests.
const showsAlwaysScope = computed(() => pipeline.value.event?.startsWith('pull_request') ?? false);
const { prettyRef } = usePipeline(pipeline);
const alwaysConfirmTitle = computed(() =>
  showsAlwaysScope.value
    ? i18n.t('repo.pipeline.protected.always_confirm_title_pr', { pr: prettyRef.value, author: triggeredBy.value })
    : i18n.t('repo.pipeline.protected.always_confirm_title_ref', { ref: prettyRef.value }),
);
const alwaysConfirmGrant = computed(() =>
  showsAlwaysScope.value
    ? i18n.t('repo.pipeline.protected.always_confirm_grant_pr', { number: pipeline.value.number })
    : i18n.t('repo.pipeline.protected.always_confirm_grant_ref', { number: pipeline.value.number }),
);

const isApproving = computed(() => pendingDecision.value === 'approve');
const isApprovingAlways = computed(() => pendingDecision.value === 'approve-always');
const isDeclining = computed(() => pendingDecision.value === 'decline');
const isBusy = computed(() => pendingDecision.value !== null);

async function decide(decision: PipelineDecision, action: () => Promise<void>) {
  if (pendingDecision.value !== null) return;
  pendingDecision.value = decision;
  try {
    await action();
  } finally {
    pendingDecision.value = null;
  }
}

async function approve() {
  try {
    await decide('approve', async () => {
      const approved = await apiClient.approvePipeline(repo.value.id, `${pipeline.value.number}`);
      pipelineStore.setPipeline(repo.value.id, approved);
      announce(i18n.t('repo.pipeline.protected.notify_text_approve_success'));
    });
  } catch (error) {
    // The API client has already reported the failed request.
    console.error(error);
  }
}

// The two confirmed decisions reject on failure, which keeps their dialog open.
async function approveAlways() {
  await decide('approve-always', async () => {
    const approved = await apiClient.approveAlwaysPipeline(repo.value.id, `${pipeline.value.number}`);
    pipelineStore.setPipeline(repo.value.id, approved);
    notifications.notify({
      title: i18n.t('repo.pipeline.protected.notify_text_approve_always_success'),
      type: 'success',
    });
  });
}

async function decline() {
  await decide('decline', async () => {
    await apiClient.declinePipeline(repo.value.id, `${pipeline.value.number}`);
    await pipelineStore.loadPipeline(repo.value.id, pipeline.value.number);
    announce(i18n.t('repo.pipeline.protected.notify_text_decline_success'));
  });
}
</script>
