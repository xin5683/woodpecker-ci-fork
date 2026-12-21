<template>
  <div v-if="!agent.retired" class="flex items-center gap-2">
    <Button
      v-if="agent.restart_requested || agent.restart_queued"
      variant="outline"
      size="sm"
      :disabled="isLoading"
      data-testid="agent-restart-cancel"
      @click="cancelRestart"
    >
      <Icon v-if="isLoading" name="loading" class="h-4 w-4 animate-spin" />
      {{ $t('admin.settings.agents.restart.cancel') }}
    </Button>
    <span v-else :title="acceptsRestart ? undefined : notAcceptedHint">
      <Button
        variant="outline"
        size="sm"
        :disabled="!acceptsRestart || isLoading"
        data-testid="agent-restart-request"
        @click="confirmOpen = true"
      >
        <Icon v-if="isLoading" name="loading" class="h-4 w-4 animate-spin" />
        <Icon v-else name="ph:arrow-clockwise" class="h-4 w-4" />
        {{ $t('admin.settings.agents.restart.request') }}
      </Button>
    </span>

    <AlertDialog v-model:open="confirmOpen">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('admin.settings.agents.restart.confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('admin.settings.agents.restart.confirm_text') }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction data-testid="agent-restart-confirm" :action="requestRestart">
            {{ $t('admin.settings.agents.restart.request') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
</template>

<script lang="ts" setup>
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
import useConfig from '~/compositions/useConfig';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useNotifications from '~/compositions/useNotifications';
import { announce } from '~/lib/announce';
import { agentAcceptsRestart } from '~/lib/agent-utils';
import type { Agent } from '~/lib/api/types';

const props = defineProps<{
  agent: Agent;
}>();

const emit = defineEmits<{
  updated: [agent: Agent];
}>();

const apiClient = useApiClient();
const notifications = useNotifications();
const { t } = useI18n();

const confirmOpen = ref(false);
const config = useConfig();
const acceptsRestart = computed(() =>
  agentAcceptsRestart(props.agent, config.agentAutoRestart?.restart_by_default === true),
);
const notAcceptedHint = computed(() => {
  if (props.agent.remote_update === 'off') return t('admin.settings.agents.restart.opted_out');
  if (props.agent.remote_update === 'default') return t('admin.settings.agents.restart.server_default_off');
  return t('admin.settings.agents.restart.not_accepted');
});

function notifyError(err: unknown) {
  notifications.notify({
    title: t('notify_title_error'),
    text: err instanceof Error ? err.message : String(err),
    type: 'error',
  });
}

const { doSubmit: requestRestart, isLoading: requesting } = useAsyncAction(async () => {
  emit('updated', await apiClient.requestAgentRestart(props.agent.id));
  announce(t('admin.settings.agents.restart.requested'));
}, notifyError);

const { doSubmit: cancelRestart, isLoading: cancelling } = useAsyncAction(async () => {
  emit('updated', await apiClient.cancelAgentRestart(props.agent.id));
}, notifyError);

const isLoading = computed(() => requesting.value || cancelling.value);
</script>
