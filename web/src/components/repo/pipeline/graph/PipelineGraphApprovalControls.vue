<template>
  <div
    data-testid="graph-approval"
    class="flex flex-wrap items-center gap-2 text-xs"
    :title="canApprove ? undefined : t('workflow.approval.cant_approve')"
  >
    <span class="flex items-center gap-1 text-muted-foreground" :title="t('workflow.approval.approvers')">
      <Icon name="ph:lock" class="h-3.5 w-3.5" />
      {{ approversLabel }}
    </span>
    <span v-if="deadlineLabel" class="text-muted-foreground">{{ deadlineLabel }}</span>
    <Button
      size="sm"
      class="h-7 px-2.5 text-xs"
      data-testid="graph-approve"
      :disabled="!canApprove || isBusy"
      @click="approve"
    >
      <Icon v-if="isApproving" name="spinner" class="h-3.5 w-3.5 animate-spin" />
      {{ t('workflow.approval.approve') }}
    </Button>
    <Button
      size="sm"
      variant="outline"
      class="h-7 px-2.5 text-xs text-destructive"
      data-testid="graph-decline"
      :disabled="!canApprove || isBusy"
      @click="confirmOpen = true"
    >
      <Icon v-if="isDeclining" name="spinner" class="h-3.5 w-3.5 animate-spin" />
      {{ t('workflow.approval.decline') }}
    </Button>

    <AlertDialog :open="confirmOpen">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{
            t('repo.pipeline.graph.decline_confirm_title', { workflow: workflow.name })
          }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ t('repo.pipeline.graph.decline_confirm_text', { workflow: workflow.name }) }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel @click="confirmOpen = false">{{ t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction
            data-testid="graph-decline-confirm"
            class="bg-destructive text-white hover:bg-destructive/90"
            :action="decline"
          >
            {{ t('workflow.approval.decline') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import Icon from '~/components/atomic/Icon.vue';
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
import useApiClient from '~/compositions/useApiClient';
import { useDate } from '~/compositions/useDate';
import useNotifications from '~/compositions/useNotifications';
import { announce } from '~/lib/announce';
import type { PipelineWorkflow } from '~/lib/api/types';

const props = defineProps<{
  repoId: number;
  pipelineNumber: number;
  workflow: PipelineWorkflow;
  // Whether the signed-in user is one of the gate's approvers.
  canApprove: boolean;
  // Unix seconds, ticking, for the countdown to the gate's timeout.
  now: number;
}>();

const emit = defineEmits<{
  updated: [];
}>();

const { t } = useI18n();
const apiClient = useApiClient();
const notifications = useNotifications();
const { prettyDuration } = useDate();

const isApproving = ref(false);
const isDeclining = ref(false);
const isBusy = computed(() => isApproving.value || isDeclining.value);
const confirmOpen = ref(false);

const approversLabel = computed(() => {
  const users = props.workflow.approval_users ?? [];
  const teams = (props.workflow.approval_teams ?? []).map((team) => `@${team}`);
  const all = [...users, ...teams];
  return all.length > 0 ? all.join(', ') : t('workflow.approval.no_approvers');
});

const deadlineLabel = computed(() => {
  const deadline = props.workflow.approval_deadline;
  if (!deadline || deadline <= 0) return '';
  const remaining = deadline - props.now;
  if (remaining <= 0) return t('workflow.approval.expired');
  return t('workflow.approval.expires_in', { delta: prettyDuration(remaining * 1000) });
});

async function act(kind: 'approve' | 'decline') {
  const busy = kind === 'approve' ? isApproving : isDeclining;
  busy.value = true;
  try {
    if (kind === 'approve') {
      await apiClient.workflowApprove(props.repoId, props.pipelineNumber, props.workflow.id);
    } else {
      await apiClient.workflowDecline(props.repoId, props.pipelineNumber, props.workflow.id);
    }
    announce(
      kind === 'approve'
        ? t('workflow.approval.notify_approve_success')
        : t('workflow.approval.notify_decline_success'),
    );
    emit('updated');
  } catch (error) {
    notifications.notify({
      title: t('notify_title_error'),
      text: error instanceof Error ? error.message : t('unknown_error'),
      type: 'error',
    });
  } finally {
    busy.value = false;
  }
}

function approve() {
  if (!props.canApprove || isBusy.value) return;
  void act('approve');
}

async function decline() {
  if (!props.canApprove || isBusy.value) return;
  await act('decline');
}
</script>
