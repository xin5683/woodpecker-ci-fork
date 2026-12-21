<template>
  <span
    v-if="indicator"
    class="inline-flex items-center gap-1 font-sans text-xs whitespace-nowrap"
    :class="indicator.color"
    :title="indicator.title"
    data-testid="agent-compatibility"
    :data-compatibility="compatibility"
  >
    <Icon :name="indicator.icon" class="h-4 w-4 shrink-0" />
    <span>{{ indicator.label }}</span>
  </span>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import useConfig from '~/compositions/useConfig';
import { getAgentCompatibility } from '~/lib/agent-utils';
import type { Agent } from '~/lib/api/types';

const props = defineProps<{
  agent: Pick<Agent, 'version' | 'protocol_version'>;
}>();

const { t } = useI18n();
const config = useConfig();

const compatibility = computed(() => getAgentCompatibility(props.agent, config.version, config.agentProtocol));

const indicator = computed(() => {
  const params = {
    agent: props.agent.protocol_version,
    server: config.agentProtocol?.version,
    min: config.agentProtocol?.min_agent,
  };
  switch (compatibility.value) {
    case 'incompatible':
      return {
        icon: 'alert' as const,
        color: 'text-status-failure',
        label: t('admin.settings.agents.version.incompatible_label'),
        title: t('admin.settings.agents.version.incompatible', params),
      };
    case 'outdated':
      return {
        icon: 'alert' as const,
        color: 'text-warning',
        label: t('admin.settings.agents.version.outdated_label'),
        title: t('admin.settings.agents.version.outdated', params),
      };
    case 'release_differs':
      return {
        icon: 'info' as const,
        color: 'text-muted-foreground',
        label: t('admin.settings.agents.version.mismatch_label'),
        title: t('admin.settings.agents.version.mismatch'),
      };
    default:
      return null;
  }
});
</script>
