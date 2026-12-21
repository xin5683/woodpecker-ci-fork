<template>
  <div class="space-y-6">
    <!-- The agent does not take part in its host's budget -->
    <Alert
      v-if="agent.host_capacity_warning"
      :variant="agent.host_capacity_warning === 'host_file_not_visible' ? 'destructive' : 'default'"
      data-testid="agent-host-capacity-warning"
    >
      <Icon name="ph:warning" class="h-4 w-4" />
      <template v-if="agent.host_capacity_warning === 'host_file_not_visible'">
        <AlertTitle>{{ $t('admin.settings.agents.host_capacity_warning.host_file_not_visible.title') }}</AlertTitle>
        <AlertDescription>
          {{ $t('admin.settings.agents.host_capacity_warning.host_file_not_visible.desc') }}
        </AlertDescription>
      </template>
      <template v-else>
        <AlertTitle>{{ $t('admin.settings.agents.host_capacity_warning.not_reported.title') }}</AlertTitle>
        <AlertDescription>{{ $t('admin.settings.agents.host_capacity_warning.not_reported.desc') }}</AlertDescription>
      </template>
    </Alert>

    <div class="grid grid-cols-2 items-start gap-x-6 gap-y-4 md:grid-cols-3" data-testid="agent-stats">
      <div class="flex min-w-0 flex-wrap items-end gap-x-2 wrap-anywhere">
        <StatTile :label="$t('admin.settings.agents.version.label')" :value="agent.version || '—'" />
        <AgentCompatibilityIcon v-if="agent.version" class="pb-1.5" :agent="agent" />
      </div>
      <StatTile :label="$t('admin.settings.agents.workflows.in_use')" :value="workflowsInUse" />
      <div class="col-span-2 min-w-0 md:col-span-1">
        <StatTile :label="$t('admin.settings.agents.last_contact.label')" :value="lastSeen" />
        <p v-if="healthDetail" class="mt-1 text-sm text-muted-foreground" data-testid="agent-health-detail">
          {{ healthDetail }}
        </p>
      </div>
    </div>

    <dl :class="factsClass" class="border-t pt-4" data-testid="agent-facts">
      <template v-for="fact in facts" :key="fact.label">
        <dt class="text-muted-foreground">{{ fact.label }}</dt>
        <dd class="min-w-0 tabular-nums wrap-anywhere">{{ fact.value }}</dd>
      </template>
      <dt class="text-muted-foreground">{{ $t('admin.settings.agents.scope.label') }}</dt>
      <dd class="min-w-0">
        <AgentScope :agent="agent" />
      </dd>
      <dt class="text-muted-foreground">{{ $t('admin.settings.agents.agent_id') }}</dt>
      <dd class="text-muted-foreground tabular-nums">{{ agent.id }}</dd>
      <dt class="text-muted-foreground md:col-start-1">{{ $t('admin.settings.agents.section_labels') }}</dt>
      <dd class="flex min-w-0 flex-wrap gap-x-3 gap-y-1 md:col-span-3" data-testid="agent-labels">
        <template v-if="labels.length > 0">
          <code v-for="label in labels" :key="label" class="text-xs wrap-anywhere">{{ label }}</code>
        </template>
        <span v-else class="text-muted-foreground">{{ $t('admin.settings.agents.no_custom_labels') }}</span>
      </dd>
    </dl>

    <!-- Host budget shared with the agents reporting the same host group -->
    <section v-if="agent.host_group" class="space-y-3 border-t pt-4" data-testid="agent-host-budget">
      <div>
        <h2 class="heading-group">{{ $t('admin.settings.agents.section_host_budget') }}</h2>
        <p class="text-sm text-muted-foreground">{{ $t('admin.settings.agents.host_budget_hint') }}</p>
      </div>
      <dl :class="factsClass">
        <template v-for="row in hostRows" :key="row.resource">
          <dt class="text-muted-foreground">
            {{
              row.resource === 'mem'
                ? $t('admin.settings.agents.host_in_use_mem')
                : $t('admin.settings.agents.host_in_use_cpus')
            }}
          </dt>
          <dd class="min-w-0">
            <span class="tabular-nums" :class="{ 'text-destructive': row.over }">{{ row.usage }}</span>
            <Progress
              :model-value="row.percent"
              class="mt-1 h-1.5 max-w-56"
              :class="{ '[&>[data-slot=progress-indicator]]:bg-destructive': row.over }"
            />
          </dd>
        </template>
        <dt class="text-muted-foreground">{{ $t('admin.settings.agents.host_group') }}</dt>
        <dd class="min-w-0 font-mono wrap-anywhere">{{ agent.host_group }}</dd>
        <template v-for="fact in hostBudgetFacts" :key="fact.label">
          <dt class="text-muted-foreground">{{ fact.label }}</dt>
          <dd class="min-w-0 tabular-nums">{{ fact.value }}</dd>
        </template>
      </dl>
    </section>
  </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import AgentCompatibilityIcon from '~/components/agent/AgentCompatibilityIcon.vue';
import AgentScope from '~/components/agent/AgentScope.vue';
import Icon from '~/components/atomic/Icon.vue';
import StatTile from '~/components/layout/StatTile.vue';
import { Alert, AlertDescription, AlertTitle } from '~/components/ui/alert';
import { Progress } from '~/components/ui/progress';
import { useDate } from '~/compositions/useDate';
import {
  formatBytes,
  formatCPUQuota,
  formatHostCores,
  formatHostOthers,
  formatMilliCPUs,
  getAgentStatusTitle,
  getAgentStatusTone,
  hostBudgetRows,
} from '~/lib/agent-utils';
import type { Agent } from '~/lib/api/types';

const props = defineProps<{
  agent: Agent;
}>();

const { t } = useI18n();
const date = useDate();

const factsClass =
  'grid grid-cols-[max-content_minmax(0,1fr)] items-baseline gap-x-4 gap-y-2 text-sm md:grid-cols-[max-content_minmax(0,1fr)_max-content_minmax(0,1fr)]';

const workflowsInUse = computed(() => `${props.agent.running_workflows ?? 0} / ${props.agent.capacity || 0}`);
const lastSeen = computed(() =>
  props.agent.last_contact ? date.timeAgo(props.agent.last_contact * 1000) : t('admin.settings.agents.never'),
);

// The header only has room for one word, which does not say why an agent that was seen
// seconds ago can still be offline.
const healthDetail = computed(() => {
  const tone = getAgentStatusTone(props.agent);
  return tone === 'warn' || tone === 'bad' ? getAgentStatusTitle(props.agent, t) : undefined;
});

const facts = computed(() => {
  const { agent } = props;
  const rows: { label: string; value: string }[] = [];
  if (agent.backend === 'docker') {
    rows.push(
      { label: t('admin.settings.agents.limit_mem'), value: formatBytes(agent.limit_mem, t) },
      { label: t('admin.settings.agents.limit_cpu_quota'), value: formatCPUQuota(agent.limit_cpu_quota, t) },
    );
  }
  if (agent.host_mem > 0) {
    rows.push({ label: t('admin.settings.agents.host_mem'), value: formatBytes(agent.host_mem, t) });
  }
  if (agent.host_cpus > 0) {
    rows.push({ label: t('admin.settings.agents.host_cpus'), value: formatHostCores(agent.host_cpus, t) });
  }
  if (agent.host_cpu_model) {
    rows.push({ label: t('admin.settings.agents.host_cpu_model'), value: agent.host_cpu_model });
  }
  if (agent.protocol_version) {
    rows.push({ label: t('admin.settings.agents.version.protocol'), value: String(agent.protocol_version) });
  }
  if (agent.build_date) {
    rows.push({ label: t('admin.settings.agents.build_date'), value: agent.build_date });
  }
  if (agent.priority) {
    rows.push({ label: t('admin.settings.agents.priority_label'), value: String(agent.priority) });
  }
  return rows;
});

const labels = computed(() => Object.entries(props.agent.custom_labels ?? {}).map(([key, val]) => `${key}=${val}`));

const hostRows = computed(() => (props.agent.host ? hostBudgetRows(props.agent.host, t) : []));
const hostBudgetFacts = computed(() => {
  const { agent } = props;
  return [
    { label: t('admin.settings.agents.host_budget_mem'), value: formatBytes(agent.host_budget_mem, t) },
    { label: t('admin.settings.agents.host_budget_cpus'), value: formatMilliCPUs(agent.host_budget_milli_cpus, t) },
    { label: t('admin.settings.agents.workflow_mem'), value: formatBytes(agent.workflow_mem, t) },
    { label: t('admin.settings.agents.workflow_cpus'), value: formatMilliCPUs(agent.workflow_milli_cpus, t) },
    { label: t('admin.settings.agents.host_others'), value: formatHostOthers(agent, t) },
  ];
});
</script>
