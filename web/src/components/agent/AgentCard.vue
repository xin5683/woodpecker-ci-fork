<template>
  <Card class="hover:shadow-md transition-shadow duration-200" data-testid="agent-card" data-row>
    <div class="p-2">
      <!-- Header: status, name, state badges and actions -->
      <div class="flex items-start gap-3 mb-3">
        <div class="min-w-0 flex-1">
          <component :is="`h${headingLevel}`" class="text-base font-semibold truncate">
            <router-link
              :to="{ name: 'admin-agent-detail', params: { id: agent.id } }"
              class="group entity-link inline-flex items-center gap-1"
              :title="$t('admin.settings.agents.view_details')"
            >
              {{ getAgentDisplayName(agent) }}
              <Icon
                name="chevron-right"
                class="h-4 w-4 opacity-60 transition-transform group-hover:translate-x-0.5 group-hover:opacity-100"
              />
            </router-link>
          </component>
          <div class="flex flex-wrap items-center gap-x-2 gap-y-1 mt-1 text-xs text-muted-foreground">
            <AgentStatus :agent="agent" data-testid="agent-status" />
            <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
            <span aria-hidden="true">•</span>
            <span>{{ $t('admin.settings.agents.agent_id') }} {{ agent.id }}</span>
            <template v-if="agent.org_ids?.length">
              <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
              <span aria-hidden="true">•</span>
              <router-link
                v-for="org in orgs"
                :key="org.id"
                :to="`/orgs/${org.id}`"
                class="text-primary hover:underline"
              >
                {{ org.name || `${$t('admin.settings.agents.org_prefix')} ${org.id}` }}
              </router-link>
            </template>
          </div>
        </div>

        <div class="flex flex-wrap justify-end items-center gap-1 shrink-0">
          <Badge v-if="agent.no_schedule" :label="$t('disabled')" />
          <Badge
            v-if="agent.restart_requested"
            :label="$t('admin.settings.agents.restart.pending')"
            data-testid="agent-restart-pending"
          />
          <Badge
            v-else-if="agent.restart_queued"
            :label="$t('admin.settings.agents.restart.queued')"
            :title="$t('admin.settings.agents.restart.queued_hint')"
            data-testid="agent-restart-queued"
          />
          <RowActions
            v-if="canManage"
            :name="getAgentDisplayName(agent)"
            :loading="isDeleting"
            :actions="[
              { label: $t('admin.settings.agents.edit_agent'), icon: 'edit', onSelect: () => emit('edit') },
              {
                label: $t('admin.settings.agents.delete_agent'),
                icon: 'trash',
                destructive: true,
                disabled: isDeleting,
                onSelect: () => emit('delete'),
              },
            ]"
          />
          <Icon v-else name="visibility-private" class="h-6 w-6 text-muted-foreground" />
        </div>
      </div>

      <!-- Info grid -->
      <div class="grid grid-cols-2 lg:grid-cols-4 gap-x-3 gap-y-4">
        <div class="flex flex-col min-w-0">
          <span class="text-xs font-medium text-muted-foreground mb-1">{{
            $t('admin.settings.agents.version.label')
          }}</span>
          <span v-if="agent.version" class="text-sm font-mono text-foreground flex flex-wrap items-center gap-1">
            {{ agent.version }}
            <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
            <span v-if="agent.build_date" class="text-muted-foreground">({{ agent.build_date }})</span>
            <AgentCompatibilityIcon :agent="agent" />
          </span>
          <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
          <span v-else class="text-sm text-muted-foreground" aria-label="not available">—</span>
        </div>

        <div class="flex flex-col">
          <span class="text-xs font-medium text-muted-foreground mb-1">{{
            $t('admin.settings.agents.last_contact.label')
          }}</span>
          <span class="text-sm text-foreground">
            {{ agent.last_contact ? date.timeAgo(agent.last_contact * 1000) : $t('admin.settings.agents.never') }}
          </span>
        </div>

        <div class="flex flex-col">
          <span class="text-xs font-medium text-muted-foreground mb-1">{{
            $t('admin.settings.agents.workflows.label')
          }}</span>
          <span class="text-sm text-foreground">
            <span class="font-semibold">{{ agent.running_workflows ?? 0 }}</span>
            <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
            <span class="text-muted-foreground" aria-hidden="true"> / </span>
            <span class="text-muted-foreground">{{ agent.capacity || 0 }}</span>
          </span>
          <Progress v-if="agent.capacity > 0" :model-value="slotPercent" class="h-1.5 mt-1.5 max-w-40" />
        </div>

        <!-- Host budget when the agent shares one, its own resources otherwise -->
        <div v-if="agent.host || agent.host_capacity_warning" class="flex flex-col min-w-0" data-testid="agent-host">
          <span v-if="inHostGroup" class="text-xs font-medium text-muted-foreground mb-1">
            {{ $t('admin.settings.agents.host_reservation_label') }}
          </span>
          <span v-else class="text-xs font-medium text-muted-foreground mb-1 truncate">
            {{ $t('admin.settings.agents.host_label') }}
            <span v-if="agent.host?.name" class="font-mono text-foreground">{{ agent.host.name }}</span>
          </span>
          <div v-for="row in budgetRows" :key="row.resource" class="text-xs mb-1 max-w-56">
            <div class="flex justify-between gap-2">
              <span class="text-muted-foreground">{{
                row.resource === 'mem'
                  ? $t('admin.settings.agents.resource_mem')
                  : $t('admin.settings.agents.resource_cpu')
              }}</span>
              <span :class="row.over ? 'text-destructive font-medium' : 'text-foreground'">{{ row.usage }}</span>
            </div>
            <Progress
              :model-value="row.percent"
              class="h-1.5 mt-0.5"
              :class="{ '[&>[data-slot=progress-indicator]]:bg-destructive': row.over }"
            />
          </div>
          <span v-if="reservation && inHostGroup" class="text-sm text-foreground">{{ reservation }}</span>
          <span v-else-if="reservation" class="text-xs text-muted-foreground">
            {{ $t('admin.settings.agents.host_reservation', { reservation }) }}
          </span>
          <UiBadge
            v-if="agent.host_capacity_warning === 'host_file_not_visible'"
            variant="destructive"
            class="mt-1 w-fit"
            :title="$t('admin.settings.agents.host_capacity_warning.host_file_not_visible.desc')"
            data-testid="agent-host-warning"
          >
            {{ $t('admin.settings.agents.host_capacity_warning.host_file_not_visible.title') }}
          </UiBadge>
          <UiBadge
            v-else-if="agent.host_capacity_warning === 'not_reported'"
            variant="neutral"
            class="mt-1 w-fit"
            :title="$t('admin.settings.agents.host_capacity_warning.not_reported.desc')"
            data-testid="agent-host-warning"
          >
            {{ $t('admin.settings.agents.host_capacity_warning.not_reported.title') }}
          </UiBadge>
        </div>
        <div
          v-else-if="hasAgentResources(agent)"
          class="flex flex-col"
          :title="$t('admin.settings.agents.resource_hint')"
        >
          <span class="text-xs font-medium text-muted-foreground mb-1">{{
            $t('admin.settings.agents.section_resources')
          }}</span>
          <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
          <span class="text-sm text-foreground">
            <span class="text-muted-foreground"
              >{{ $t('admin.settings.agents.resource_mem') }}<span aria-hidden="true">:</span></span
            >
            {{ formatAgentMemory(agent, t) }}
          </span>
          <span class="text-sm text-foreground">
            <span class="text-muted-foreground"
              >{{ $t('admin.settings.agents.resource_cpu') }}<span aria-hidden="true">:</span></span
            >
            {{ formatAgentCPU(agent, t) }}
          </span>
          <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
        </div>
      </div>

      <!-- Labels -->
      <Separator class="my-3" />
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-xs font-medium text-muted-foreground mr-1">{{ $t('admin.settings.agents.labels') }}</span>
        <UiBadge v-if="agent.owner_id === -1" variant="secondary" :title="$t('admin.settings.agents.type.system_desc')">
          {{ $t('admin.settings.agents.type.system') }}
        </UiBadge>
        <UiBadge v-else-if="!agent.org_ids?.length" variant="secondary">
          {{ $t('admin.settings.agents.type.global') }}
        </UiBadge>
        <Badge v-if="agent.platform" :label="$t('admin.settings.agents.platform.badge')" :value="agent.platform" />
        <Badge v-if="agent.backend" :label="$t('admin.settings.agents.backend.badge')" :value="agent.backend" />
        <Badge
          v-if="agent.priority"
          :label="$t('admin.settings.agents.priority.badge')"
          :value="String(agent.priority)"
        />
        <span
          v-for="(value, key) in agent.custom_labels"
          :key="`${key}-${value}`"
          class="inline-flex items-center px-2 py-0.5 text-xs rounded-full border border-dashed text-muted-foreground"
          :title="`${key}=${value}`"
        >
          <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
          <span class="font-medium text-foreground">{{ key }}<span aria-hidden="true">:</span></span>
          <span class="ml-1">{{ value }}</span>
        </span>
      </div>
    </div>
  </Card>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import AgentCompatibilityIcon from '~/components/agent/AgentCompatibilityIcon.vue';
import AgentStatus from '~/components/agent/AgentStatus.vue';
import Badge from '~/components/atomic/Badge.vue';
import Icon from '~/components/atomic/Icon.vue';
import RowActions from '~/components/layout/RowActions.vue';
import { Badge as UiBadge } from '~/components/ui/badge';
import Card from '~/components/ui/card/Card.vue';
import { Progress } from '~/components/ui/progress';
import { Separator } from '~/components/ui/separator';
import { useDate } from '~/compositions/useDate';
import { useHeadingLevel } from '~/compositions/useHeadingLevel';
import type { Agent } from '~/lib/api/types';
import {
  agentOrgs,
  formatAgentCPU,
  formatAgentMemory,
  formatWorkflowReservation,
  getAgentDisplayName,
  hasAgentResources,
  hostBudgetRows,
} from '~/lib/agent-utils';

const props = defineProps<{
  agent: Agent;
  // inHostGroup leaves the host usage to the group the card is listed in.
  inHostGroup?: boolean;
  canManage: boolean;
  isDeleting: boolean;
}>();

const emit = defineEmits<{
  edit: [];
  delete: [];
}>();

const date = useDate();
const { t } = useI18n();
const headingLevel = useHeadingLevel();

const orgs = computed(() => agentOrgs(props.agent));
const slotPercent = computed(() =>
  props.agent.capacity > 0 ? Math.min(100, ((props.agent.running_workflows ?? 0) / props.agent.capacity) * 100) : 0,
);
const budgetRows = computed(() => (props.agent.host && !props.inHostGroup ? hostBudgetRows(props.agent.host, t) : []));
const reservation = computed(() => (props.agent.host_group ? formatWorkflowReservation(props.agent, t) : ''));
</script>
