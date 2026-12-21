<!--
  Says that what the app shows may be out of date, on whichever page the reader is.
-->
<template>
  <span role="status" class="contents">
    <span
      v-if="pipelineStore.sseLost"
      class="inline-flex min-w-0 items-center gap-1.5 text-xs font-medium whitespace-nowrap text-warning"
      data-testid="live-updates-paused"
      :title="$t('repo.pipeline.live_paused')"
    >
      <Icon name="spinner" class="size-3.5 shrink-0 animate-spin" />
      <span class="max-sm:hidden">{{ $t('repo.pipeline.live_paused') }}</span>
      <span class="sm:hidden">{{ $t('repo.pipeline.live_reconnecting') }}</span>
    </span>
  </span>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import { usePipelineStore } from '~/store/pipelines';

const pipelineStore = usePipelineStore();
</script>
