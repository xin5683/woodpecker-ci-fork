<template>
  <div
    class="flex items-center justify-center"
    role="img"
    :aria-label="title || statusDescriptions[status]"
    :title="title || $t('repo.pipeline.status.status', { status: statusDescriptions[status] })"
  >
    <Transition name="status-swap" mode="out-in">
      <svg
        v-if="status === 'killed' && !service"
        key="cancelled"
        :width="size"
        :height="size"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        class="text-muted-foreground"
        aria-hidden="true"
      >
        <circle cx="12" cy="12" r="9" />
        <path d="M6 18 18 6" />
      </svg>
      <PipelineGraphStateIcon
        v-else-if="status === 'skipped' && !service"
        key="skipped"
        state="skipped"
        :size="size"
        class="max-h-full max-w-full"
        aria-hidden="true"
      />
      <Icon
        v-else-if="service || !(status === 'preparing' || status === 'running' || status === 'started')"
        :key="`icon-${status}`"
        :name="
          service
            ? 'mdi-wind-power-outline'
            : status === 'preparing'
              ? 'status-pending'
              : status === 'blocked'
                ? 'pause'
                : status === 'declined' || failed
                  ? 'ph:x-circle'
                  : `status-${status}`
        "
        :size="size"
        :weight="failed && !service ? 'fill' : status === 'pending' ? 'bold' : undefined"
        class="transition-colors duration-300"
        :class="pipelineStatusClasses[status]"
      />
      <div
        v-else
        key="spinner"
        class="flex items-center justify-center text-status-running"
        :style="{ width: size, height: size }"
      >
        <Icon
          name="spinner"
          weight="bold"
          :size="size"
          :class="{ 'animate-spin motion-reduce:animate-none': !still }"
        />
      </div>
    </Transition>
  </div>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import type { PipelineStatus } from '~/lib/api/types';
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import PipelineGraphStateIcon from './graph/PipelineGraphStateIcon.vue';
import { pipelineStatusClasses } from './pipeline-status';

const props = withDefaults(
  defineProps<{
    status: PipelineStatus;
    service?: boolean;
    title?: string;
    size?: string;
    /** Draw the running spinner at rest, for places that name a status rather than show a live run. */
    still?: boolean;
  }>(),
  {
    size: '1.5rem',
  },
);

// The one filled glyph, so a failure stands out by form as well as by colour.
const failed = computed(() => props.status === 'failure' || props.status === 'error');

const { t } = useI18n();

const statusDescriptions = {
  blocked: t('repo.pipeline.status.blocked'),
  declined: t('repo.pipeline.status.declined'),
  error: t('repo.pipeline.status.error'),
  failure: t('repo.pipeline.status.failure'),
  killed: t('repo.pipeline.status.killed'),
  pending: t('repo.pipeline.status.pending'),
  preparing: t('repo.pipeline.status.preparing'),
  running: t('repo.pipeline.status.running'),
  skipped: t('repo.pipeline.status.skipped'),
  started: t('repo.pipeline.status.started'),
  success: t('repo.pipeline.status.success'),
} satisfies {
  // eslint-disable-next-line no-unused-vars
  [_ in PipelineStatus]: string;
};
</script>

<style scoped>
.status-swap-enter-active,
.status-swap-leave-active {
  transition: opacity 0.15s ease;
}

.status-swap-enter-from,
.status-swap-leave-to {
  opacity: 0;
}
</style>
