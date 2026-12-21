import { ref } from 'vue';

export type PipelineDecision = 'approve' | 'approve-always' | 'decline';

// The desktop and mobile layouts each mount the approval panel, and a pipeline gets one decision.
export const pendingDecision = ref<PipelineDecision | null>(null);
