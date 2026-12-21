<template>
  <ul
    class="grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-x-4 gap-y-1 rounded-md border bg-card p-2"
    data-testid="queue-agents"
  >
    <li v-for="agent in sortedAgents" :key="agent.id">
      <router-link
        :to="{ name: 'admin-agent-detail', params: { id: agent.id } }"
        class="flex min-h-9 items-center gap-2 rounded-sm px-2 text-sm hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none max-md:min-h-11"
      >
        <StatusIndicator :tone="getAgentStatusTone(agent)" :label="getAgentStatusTitle(agent, t)" hide-label />
        <span class="min-w-0 flex-1 truncate" :title="agent.name">{{ agent.name }}</span>
        <span class="shrink-0 text-muted-foreground tabular-nums">
          {{ $t('admin.settings.queue.agent_load', { used: agent.running, total: agent.capacity }) }}
        </span>
      </router-link>
    </li>
  </ul>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import StatusIndicator from '~/components/atomic/StatusIndicator.vue';
import { getAgentStatusTitle, getAgentStatusTone } from '~/lib/agent-utils';
import type { QueueAgent } from '~/lib/api/types';

const props = defineProps<{
  agents: QueueAgent[];
}>();

const { t } = useI18n();

// The agents worth a look come first: those doing work, then those that cannot.
const rank = { bad: 1, warn: 1, off: 2, ok: 3 };
const sortedAgents = computed(() =>
  props.agents.toSorted((a, b) => {
    if (a.running > 0 !== b.running > 0) return a.running > 0 ? -1 : 1;
    return rank[getAgentStatusTone(a)] - rank[getAgentStatusTone(b)] || a.name.localeCompare(b.name);
  }),
);
</script>
