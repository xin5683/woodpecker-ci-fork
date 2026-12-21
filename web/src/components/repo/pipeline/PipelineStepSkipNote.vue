<template>
  <span
    v-if="step.state === 'skipped'"
    class="shrink-0 text-xs text-muted-foreground"
    data-testid="step-skipped"
    :title="reason"
  >
    {{ $t('repo.pipeline.status.skipped') }}
  </span>
</template>

<script lang="ts" setup>
import { useGraphStepText } from '~/components/repo/pipeline/graph/useGraphStepText';
import type { InjectKeys } from '~/compositions/useInjectProvide';
import type { PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import { stepSkipReasons } from '~/lib/step-skip-reason';
import { computed, inject } from 'vue';

const props = defineProps<{
  step: PipelineStep;
  workflow: PipelineWorkflow;
}>();

const pipeline = inject<InjectKeys['pipeline'] | undefined>('pipeline', undefined);
const { skipReasonLabel } = useGraphStepText();

const reason = computed(() =>
  skipReasonLabel(stepSkipReasons(props.workflow, pipeline?.value.status ?? props.workflow.state).get(props.step.pid)),
);
</script>
