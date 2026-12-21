import { computed, toRef } from 'vue';

import usePipelineFeed from '~/compositions/usePipelineFeed';

/** The queue's counts, shared by the sidebar summary and the phone header. */
export function useQueueCounts() {
  const pipelineFeed = usePipelineFeed();
  const activePipelines = toRef(pipelineFeed, 'activePipelines');
  const pendingWorkflowApprovals = toRef(pipelineFeed, 'pendingWorkflowApprovals');

  const runningCount = computed(
    () => activePipelines.value.filter((p) => p.status === 'running' || p.status === 'started').length,
  );
  const pendingCount = computed(() => activePipelines.value.filter((p) => p.status === 'pending').length);
  const blockedCount = computed(() => activePipelines.value.filter((p) => p.status === 'blocked').length);
  // Workflow-level gates the user can act on; the endpoint already filters by approver permission.
  const workflowApprovalCount = computed(() => pendingWorkflowApprovals.value.length);
  const approvalCount = computed(() => blockedCount.value + workflowApprovalCount.value);
  const totalCount = computed(() => runningCount.value + pendingCount.value + approvalCount.value);

  return { runningCount, pendingCount, blockedCount, workflowApprovalCount, approvalCount, totalCount };
}
