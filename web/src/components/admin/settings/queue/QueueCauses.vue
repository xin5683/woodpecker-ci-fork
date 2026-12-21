<template>
  <ul class="divide-y rounded-md border bg-card" data-testid="queue-causes">
    <li v-for="cause in causes" :key="cause.key">
      <button
        type="button"
        class="flex min-h-11 w-full items-center gap-3 px-3 py-2 text-left text-sm hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
        data-testid="queue-cause"
        @click="emit('show', cause)"
      >
        <span class="min-w-6 text-center font-semibold text-status-failure tabular-nums">{{ cause.count }}</span>
        <span class="min-w-0 flex-1 wrap-anywhere">{{ describe(cause) }}</span>
        <Icon name="chevron-right" class="size-4 shrink-0 text-muted-foreground" />
      </button>
    </li>
  </ul>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import type { QueueCause } from '~/lib/queue';

defineProps<{
  causes: QueueCause[];
  describe: (cause: QueueCause) => string;
}>();

const emit = defineEmits<{
  show: [cause: QueueCause];
}>();
</script>
