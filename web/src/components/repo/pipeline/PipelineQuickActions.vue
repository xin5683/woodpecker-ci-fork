<template>
  <div class="flex items-center gap-1">
    <div role="group" :aria-label="$t('list_rows.quick_status')" class="flex items-center gap-1 border-l pl-2">
      <Button
        v-for="option in QUICK_STATUSES"
        :key="option"
        variant="ghost"
        size="sm"
        :aria-pressed="status === option"
        :aria-label="statusLabels[option]"
        :title="statusLabels[option]"
        :class="[{ 'bg-accent text-accent-foreground': status === option }, QUICK_BUTTON_CLASSES[option]]"
        @click="status = status === option ? '' : option"
      >
        <!-- A filter names a state; only a live run should spin. -->
        <PipelineStatusIcon :status="option" size="0.875rem" still />
        <span :class="QUICK_LABEL_CLASSES[option]">{{ statusLabels[option] }}</span>
      </Button>
    </div>
    <!-- Deploys are rare, so a pipeline list full of pushes buries them; one click lists only those. -->
    <Button
      variant="ghost"
      size="sm"
      class="hidden @min-[640px]/toolbar:inline-flex"
      :class="{ 'bg-accent text-accent-foreground': deploysOnly }"
      :aria-pressed="deploysOnly"
      :aria-label="$t('list_rows.deploys_only')"
      :title="$t('list_rows.deploys_only')"
      data-testid="quick-deploys"
      @click="toggleDeploys"
    >
      <Icon name="deployment" class="size-3.5 text-primary" />
      <span class="hidden @min-[860px]/toolbar:inline">{{ $t('repo.pipeline.event.deploy') }}</span>
    </Button>
  </div>
</template>

<script lang="ts" setup>
import { usePipelineStatusLabels } from './pipeline-status';
import PipelineStatusIcon from './PipelineStatusIcon.vue';

import { computed } from 'vue';

import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';

const status = defineModel<string>('status', { required: true });
const events = defineModel<string[]>('events', { required: true });

const DEPLOY_EVENT = 'deployment';
const deploysOnly = computed(() => events.value.includes(DEPLOY_EVENT));

function toggleDeploys() {
  events.value = deploysOnly.value
    ? events.value.filter((event) => event !== DEPLOY_EVENT)
    : [...events.value, DEPLOY_EVENT];
}

const QUICK_STATUSES = ['failure', 'running', 'blocked'] as const;

// A phone's toolbar only has room for Failed, the question most visits start with.
const QUICK_BUTTON_CLASSES = {
  failure: '',
  running: 'hidden @min-[640px]/toolbar:inline-flex',
  blocked: 'hidden @min-[640px]/toolbar:inline-flex',
};

const QUICK_LABEL_CLASSES = {
  failure: '',
  running: 'hidden @min-[860px]/toolbar:inline',
  blocked: 'hidden @min-[860px]/toolbar:inline',
};

const statusLabels = usePipelineStatusLabels();
</script>
