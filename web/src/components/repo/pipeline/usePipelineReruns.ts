import type { Ref } from 'vue';
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import useApiClient from '~/compositions/useApiClient';
import { requiredInject } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import type { Pipeline } from '~/lib/api/types';

// Shared by every rerun control of the page: the step list, the log toolbar and the
// mobile layout can each start the same rerun, and it must only be sent once.
const rerunningWorkflows = ref<Record<number, boolean>>({});
const rerunningSteps = ref<Record<number, boolean>>({});

async function runOnce(pending: Ref<Record<number, boolean>>, id: number, action: () => Promise<void>) {
  if (pending.value[id]) return;
  pending.value = { ...pending.value, [id]: true };
  try {
    await action();
  } catch (error) {
    // The API client has already reported the failed request.
    console.error(error);
  } finally {
    pending.value = { ...pending.value, [id]: false };
  }
}

export function usePipelineReruns(pipeline: Ref<Pipeline>) {
  const repo = requiredInject('repo');
  const apiClient = useApiClient();
  const notifications = useNotifications();
  const i18n = useI18n();

  async function rerunWorkflow(workflowId: number) {
    await runOnce(rerunningWorkflows, workflowId, async () => {
      await apiClient.rerunWorkflow(repo.value.id, pipeline.value.number, workflowId);
      notifications.notify({ title: i18n.t('repo.pipeline.actions.notify_text_rerun_success'), type: 'success' });
    });
  }

  async function rerunStep(workflowId: number, stepId: number) {
    await runOnce(rerunningSteps, stepId, async () => {
      await apiClient.rerunStep(repo.value.id, pipeline.value.number, workflowId, stepId);
      notifications.notify({ title: i18n.t('repo.pipeline.actions.notify_text_step_rerun_success'), type: 'success' });
    });
  }

  return { rerunningWorkflows, rerunningSteps, rerunWorkflow, rerunStep };
}
