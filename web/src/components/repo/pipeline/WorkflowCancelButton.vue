<template>
  <span :class="isLoading ? 'inline-flex shrink-0' : REVEAL_ON_ROW_HOVER">
    <IconButton
      class="shrink-0 text-muted-foreground hover:text-foreground hover:bg-accent"
      data-testid="workflow-cancel"
      :is-loading="isLoading"
      :title="$t('repo.pipeline.actions.cancel_workflow', { workflow })"
    >
      <PhStop size="1rem" weight="bold" />
    </IconButton>
  </span>
</template>

<script lang="ts" setup>
import { PhStop } from '@phosphor-icons/vue';
import IconButton from '~/components/atomic/IconButton.vue';
import { REVEAL_ON_ROW_HOVER } from '~/components/repo/pipeline/row-reveal';

defineProps<{
  workflow: string;
  isLoading?: boolean;
}>();
</script>
