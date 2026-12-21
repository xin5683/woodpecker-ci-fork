<template>
  <Collapsible v-model:open="open" as="section" data-testid="agent-host-group">
    <Card class="p-3 bg-muted/40">
      <div class="flex flex-col gap-3 lg:flex-row lg:items-start lg:gap-6">
        <div class="min-w-0 lg:flex-1">
          <CollapsibleTrigger
            class="group flex w-full min-w-0 items-center gap-2 text-left text-base font-semibold rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            data-testid="agent-host-toggle"
          >
            <Icon
              name="chevron-right"
              class="h-4 w-4 shrink-0 text-muted-foreground transition-transform duration-200"
              :class="{ 'rotate-90': open }"
            />
            <Icon name="ph:hard-drives" class="h-4 w-4 shrink-0 text-muted-foreground" />
            <span v-if="host.name" class="font-mono truncate group-hover:underline">{{ host.name }}</span>
            <span v-else class="truncate font-normal italic text-muted-foreground group-hover:underline">{{
              $t('admin.settings.agents.host_unnamed')
            }}</span>
          </CollapsibleTrigger>
          <p class="mt-1 ml-6 text-xs text-muted-foreground" :title="$t('admin.settings.agents.host_workflows_hint')">
            {{ $t('admin.settings.agents.host_agents', host.agents) }}
            <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
            <span aria-hidden="true">·</span>
            {{ $t('admin.settings.agents.host_workflows', host.workflows) }}
          </p>
          <ul v-if="!open" class="mt-2 ml-6 flex flex-wrap gap-x-3 gap-y-1" data-testid="agent-host-members">
            <li v-for="agent in host.members" :key="agent.id" class="flex min-w-0 items-center gap-1.5 text-xs">
              <AgentStatus :agent="agent" hide-label />
              <span class="truncate max-w-48">{{ getAgentDisplayName(agent) }}</span>
            </li>
          </ul>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-3 gap-x-6 gap-y-3 lg:flex lg:gap-6">
          <div class="flex flex-col lg:w-40">
            <span class="text-xs font-medium text-muted-foreground mb-1">{{
              $t('admin.settings.agents.host_slots')
            }}</span>
            <span class="text-sm text-foreground">
              <span class="font-semibold">{{ running }}</span>
              <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
              <span class="text-muted-foreground" aria-hidden="true"> / </span>
              <span class="text-muted-foreground">{{ capacity }}</span>
            </span>
            <Progress
              v-if="capacity > 0"
              :model-value="Math.min(100, (running / capacity) * 100)"
              class="h-1.5 mt-1.5"
            />
          </div>

          <div v-for="row in rows" :key="row.resource" class="flex flex-col lg:w-48" data-testid="agent-host-budget">
            <span class="text-xs font-medium text-muted-foreground mb-1">{{
              row.resource === 'mem'
                ? $t('admin.settings.agents.host_in_use_mem')
                : $t('admin.settings.agents.host_in_use_cpus')
            }}</span>
            <span class="text-sm" :class="row.over ? 'text-destructive font-medium' : 'text-foreground'">{{
              row.usage
            }}</span>
            <Progress
              :model-value="row.percent"
              class="h-1.5 mt-1.5"
              :class="{ '[&>[data-slot=progress-indicator]]:bg-destructive': row.over }"
            />
          </div>
        </div>
      </div>
    </Card>

    <CollapsibleContent class="mt-3 ml-3 pl-3 border-l-2 border-border space-y-3">
      <slot />
    </CollapsibleContent>
  </Collapsible>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import AgentStatus from '~/components/agent/AgentStatus.vue';
import Icon from '~/components/atomic/Icon.vue';
import Card from '~/components/ui/card/Card.vue';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '~/components/ui/collapsible';
import { Progress } from '~/components/ui/progress';
import type { AgentHost } from '~/lib/api/types';
import { getAgentDisplayName, hostBudgetRows } from '~/lib/agent-utils';

const props = defineProps<{
  host: AgentHost;
}>();

const open = defineModel<boolean>('open', { default: false });

const { t } = useI18n();

const rows = computed(() => hostBudgetRows(props.host, t));
// Slots of the agents listed, which leaves out agents hidden by filters.
const running = computed(() => props.host.members.reduce((sum, a) => sum + (a.running_workflows ?? 0), 0));
const capacity = computed(() => props.host.members.reduce((sum, a) => sum + (a.capacity || 0), 0));
</script>
