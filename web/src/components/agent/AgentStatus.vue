<template>
  <StatusIndicator :tone="tone" :label="hideLabel ? title : label" :hide-label="hideLabel" :title="title" />
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import StatusIndicator from '~/components/atomic/StatusIndicator.vue';
import { getAgentStatusTitle, getAgentStatusTone } from '~/lib/agent-utils';
import type { Agent } from '~/lib/api/types';

const props = defineProps<{
  agent: Agent;
  hideLabel?: boolean;
}>();

const { t } = useI18n();
const tone = computed(() => getAgentStatusTone(props.agent));
const title = computed(() => getAgentStatusTitle(props.agent, t));
const label = computed(() => {
  if (props.agent.retired) return t('admin.settings.agents.status.label_retired');
  switch (tone.value) {
    case 'ok':
      return t('admin.settings.agents.status.label_ok');
    case 'warn':
      return t('admin.settings.agents.status.label_warn');
    case 'bad':
      return t('admin.settings.agents.status.label_bad');
    default:
      return t('admin.settings.agents.status.label_off');
  }
});
</script>
