<template>
  <router-link
    :to="{ name: 'repo-pipeline', params: { stepId: step.pid }, hash: `#L${line}` }"
    class="inline-flex shrink-0 items-center gap-1 rounded-sm text-xs font-medium whitespace-nowrap text-destructive hover:underline focus-visible:outline-2 focus-visible:outline-ring"
    data-testid="file-in-failing-log"
    :title="$t('repo.pipeline.in_failing_log_title', { line, step: step.name })"
    @click.stop
  >
    <Icon name="ph:x-circle" class="size-3.5" />
    {{ $t('repo.pipeline.in_failing_log') }}
  </router-link>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import type { PipelineStep } from '~/lib/api/types';

defineProps<{
  step: PipelineStep;
  line: number;
}>();
</script>
