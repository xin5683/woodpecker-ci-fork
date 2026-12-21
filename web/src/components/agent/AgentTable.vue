<template>
  <div class="rounded-md border" data-testid="agent-table">
    <Table stacked compact>
      <TableHeader>
        <TableRow>
          <TableHead sortable :sorted="sortedBy('name')" @sort="emit('sort', 'name')">{{
            $t('admin.settings.agents.name.name')
          }}</TableHead>
          <TableHead>{{ $t('admin.settings.agents.scope.label') }}</TableHead>
          <TableHead sortable :sorted="sortedBy('status')" @sort="emit('sort', 'status')">{{
            $t('admin.settings.agents.status_column')
          }}</TableHead>
          <TableHead>{{ $t('admin.settings.agents.version.label') }}</TableHead>
          <TableHead sortable :sorted="sortedBy('capacity')" @sort="emit('sort', 'capacity')">{{
            $t('admin.settings.agents.workflows.label')
          }}</TableHead>
          <TableHead sortable :sorted="sortedBy('last_contact')" @sort="emit('sort', 'last_contact')">{{
            $t('admin.settings.agents.last_contact.label')
          }}</TableHead>
          <TableHead class="w-16"
            ><span class="sr-only">{{ $t('actions') }}</span></TableHead
          >
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="agent in agents" :key="agent.id" data-testid="agent-row">
          <TableCell class="font-medium" :data-stacked="stackedCellRole('name', 'name')">
            <router-link :to="{ name: 'admin-agent-detail', params: { id: agent.id } }" class="entity-link">
              {{ getAgentDisplayName(agent) }}
            </router-link>
          </TableCell>
          <TableCell class="max-w-56 text-sm" :data-stacked="stackedCellRole('scope', 'name')">
            <AgentScope :agent="agent" />
          </TableCell>
          <TableCell class="text-xs" :data-stacked="stackedCellRole('status', 'name', { status: 'status' })">
            <AgentStatus :agent="agent" />
          </TableCell>
          <TableCell :data-stacked="stackedCellRole('version', 'name')">
            <span v-if="agent.version" class="inline-flex items-center gap-1 font-mono">
              {{ agent.version }}
              <AgentCompatibilityIcon :agent="agent" />
            </span>
            <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
            <span v-else class="text-muted-foreground" aria-label="not available">—</span>
          </TableCell>
          <TableCell :data-stacked="stackedCellRole('workflows', 'name')">
            <div class="flex items-center gap-2">
              <span class="md:hidden">{{ $t('admin.settings.agents.workflows.label') }}</span>
              <span class="tabular-nums">
                <span class="font-semibold">{{ agent.running_workflows ?? 0 }}</span>
                <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                <span class="text-muted-foreground" aria-hidden="true"> / </span>
                <span class="text-muted-foreground">{{ agent.capacity || 0 }}</span>
              </span>
              <Progress
                v-if="agent.capacity > 0"
                :model-value="slotPercent(agent)"
                class="hidden h-1.5 w-16 lg:block"
              />
            </div>
          </TableCell>
          <TableCell
            :data-stacked="stackedCellRole('last_contact', 'name')"
            :title="agent.last_contact ? date.toLocaleString(new Date(agent.last_contact * 1000)) : undefined"
          >
            {{ agent.last_contact ? date.timeAgo(agent.last_contact * 1000) : $t('admin.settings.agents.never') }}
          </TableCell>
          <TableCell class="text-right" :data-stacked="stackedCellRole('actions', 'name')">
            <RowActions
              v-if="canManage(agent)"
              :name="getAgentDisplayName(agent)"
              :loading="isDeleting"
              :actions="[
                { label: $t('admin.settings.agents.edit_agent'), icon: 'edit', onSelect: () => emit('edit', agent) },
                {
                  label: $t('admin.settings.agents.delete_agent'),
                  icon: 'trash',
                  destructive: true,
                  disabled: isDeleting,
                  onSelect: () => emit('delete', agent),
                },
              ]"
            />
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>

<script lang="ts" setup>
import AgentCompatibilityIcon from '~/components/agent/AgentCompatibilityIcon.vue';
import AgentScope from '~/components/agent/AgentScope.vue';
import AgentStatus from '~/components/agent/AgentStatus.vue';
import RowActions from '~/components/layout/RowActions.vue';
import { Progress } from '~/components/ui/progress';
import { stackedCellRole, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '~/components/ui/table';
import { useDate } from '~/compositions/useDate';
import { getAgentDisplayName } from '~/lib/agent-utils';
import type { Agent } from '~/lib/api/types';

const props = defineProps<{
  agents: Agent[];
  canManage: (agent: Agent) => boolean;
  isDeleting: boolean;
  sort?: string;
  sortDescending?: boolean;
}>();

const emit = defineEmits<{
  edit: [agent: Agent];
  delete: [agent: Agent];
  sort: [column: string];
}>();

const date = useDate();

function sortedBy(column: string): false | 'asc' | 'desc' {
  if (props.sort !== column) return false;
  return props.sortDescending ? 'desc' : 'asc';
}

function slotPercent(agent: Agent) {
  return agent.capacity > 0 ? Math.min(100, ((agent.running_workflows ?? 0) / agent.capacity) * 100) : 0;
}
</script>
