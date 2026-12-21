<template>
  <div class="rounded-md border" data-testid="autoscaler-table">
    <Table stacked compact>
      <TableHeader>
        <TableRow>
          <TableHead sortable :sorted="sortedBy('name')" @sort="emit('sort', 'name')">{{
            $t('admin.settings.autoscalers.name.name')
          }}</TableHead>
          <TableHead sortable :sorted="sortedBy('status')" @sort="emit('sort', 'status')">{{
            $t('admin.settings.agents.status_column')
          }}</TableHead>
          <TableHead>{{ $t('admin.settings.autoscalers.agents.label') }}</TableHead>
          <TableHead>{{ $t('admin.settings.autoscalers.detail_provider') }}</TableHead>
          <TableHead>{{ $t('admin.settings.autoscalers.version.label') }}</TableHead>
          <TableHead sortable :sorted="sortedBy('last_contact')" @sort="emit('sort', 'last_contact')">{{
            $t('admin.settings.autoscalers.last_contact.label')
          }}</TableHead>
          <TableHead class="w-16" sortable :sorted="sortedBy('id')" @sort="emit('sort', 'id')">{{
            $t('admin.settings.autoscalers.id_column')
          }}</TableHead>
          <TableHead class="w-16">
            <span class="sr-only">{{ $t('actions') }}</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="autoscaler in autoscalers" :key="autoscaler.id" data-testid="autoscaler-row">
          <TableCell class="font-medium" :data-stacked="stackedCellRole('name', 'name')">
            <span class="flex min-w-0 items-center gap-2">
              <router-link
                :to="{ name: 'admin-autoscaler-detail', params: { id: autoscaler.id } }"
                class="entity-link truncate"
              >
                {{ autoscaler.name }}
              </router-link>
              <Badge v-if="!autoscaler.enabled" :label="$t('disabled')" class="shrink-0" />
            </span>
          </TableCell>
          <TableCell class="text-xs" :data-stacked="stackedCellRole('status', 'name', { status: 'status' })">
            <StatusIndicator :tone="getStatusTone(autoscaler)" :label="getStatusLabel(autoscaler)" />
          </TableCell>
          <TableCell :data-stacked="stackedCellRole('agents', 'name')">
            <span class="inline-flex items-center gap-2">
              <span class="tabular-nums">
                <span class="font-semibold">{{ autoscaler.active_agents || 0 }}</span>
                <span v-if="autoscaler.max_agents" class="text-muted-foreground">
                  <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                  <span aria-hidden="true"> / </span>
                  {{ autoscaler.max_agents }}
                </span>
              </span>
              <UiBadge
                v-if="autoscaler.pending_agents && autoscaler.pending_agents > 0"
                :variant="isPendingStale(autoscaler) ? 'failure' : 'warning'"
              >
                {{ autoscaler.pending_agents }}
                {{
                  isPendingStale(autoscaler)
                    ? $t('admin.settings.autoscalers.agents.pending_stale')
                    : $t('admin.settings.autoscalers.agents.pending')
                }}
              </UiBadge>
            </span>
          </TableCell>
          <TableCell :data-stacked="stackedCellRole('provider', 'name')">
            <span v-if="providerSummary(autoscaler)" class="max-md:hidden">{{ providerSummary(autoscaler) }}</span>
            <span v-if="autoscaler.provider" class="md:hidden">{{ autoscaler.provider }}</span>
            <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
            <span v-if="!providerSummary(autoscaler)" class="text-muted-foreground" aria-label="not available">—</span>
          </TableCell>
          <TableCell :data-stacked="stackedCellRole('version', 'name', { hidden: ['version'] })">
            <span v-if="autoscaler.version" class="font-mono">{{ autoscaler.version }}</span>
            <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
            <span v-else class="text-muted-foreground" aria-label="not available">—</span>
          </TableCell>
          <TableCell
            :data-stacked="stackedCellRole('last_contact', 'name')"
            :title="autoscaler.last_contact ? date.toLocaleString(new Date(autoscaler.last_contact * 1000)) : undefined"
          >
            {{
              autoscaler.last_contact
                ? date.timeAgo(autoscaler.last_contact * 1000)
                : $t('admin.settings.autoscalers.never')
            }}
          </TableCell>
          <TableCell
            class="tabular-nums text-muted-foreground"
            :data-stacked="stackedCellRole('id', 'name', { hidden: ['id'] })"
          >
            {{ autoscaler.id }}
          </TableCell>
          <TableCell class="text-right" :data-stacked="stackedCellRole('actions', 'name')">
            <RowActions
              v-if="canWrite"
              :name="autoscaler.name"
              :loading="isDeleting"
              :actions="[
                {
                  label: autoscaler.enabled
                    ? $t('admin.settings.autoscalers.disable')
                    : $t('admin.settings.autoscalers.enable'),
                  icon: autoscaler.enabled ? 'turn-off' : 'play',
                  onSelect: () => emit('toggleEnabled', autoscaler),
                },
                {
                  label: $t('admin.settings.autoscalers.delete_autoscaler'),
                  icon: 'trash',
                  destructive: true,
                  disabled: isDeleting,
                  onSelect: () => emit('delete', autoscaler),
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
import Badge from '~/components/atomic/Badge.vue';
import { Badge as UiBadge } from '~/components/ui/badge';
import type { StatusTone } from '~/components/atomic/StatusIndicator.vue';
import StatusIndicator from '~/components/atomic/StatusIndicator.vue';
import RowActions from '~/components/layout/RowActions.vue';
import { stackedCellRole, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '~/components/ui/table';
import { useDate } from '~/compositions/useDate';
import { useI18n } from 'vue-i18n';
import type { Autoscaler } from '~/lib/api/types';

const props = defineProps<{
  autoscalers: Autoscaler[];
  canWrite: boolean;
  isDeleting: boolean;
  sort?: string;
  sortDescending?: boolean;
}>();

const emit = defineEmits<{
  toggleEnabled: [autoscaler: Autoscaler];
  delete: [autoscaler: Autoscaler];
  sort: [column: string];
}>();

const date = useDate();
const { t } = useI18n();

function sortedBy(column: string): false | 'asc' | 'desc' {
  if (props.sort !== column) return false;
  return props.sortDescending ? 'desc' : 'asc';
}

const PROVISION_TIMEOUT_SECONDS = 300;

function providerSummary(autoscaler: Autoscaler): string {
  return [autoscaler.provider, autoscaler.region, autoscaler.instance_type].filter(Boolean).join(' · ');
}

// Check if pending agents have been pending for longer than the timeout
function isPendingStale(autoscaler: Autoscaler): boolean {
  if (!autoscaler.pending_agents || autoscaler.pending_agents <= 0 || !autoscaler.pending_since) {
    return false;
  }
  return Date.now() / 1000 - autoscaler.pending_since >= PROVISION_TIMEOUT_SECONDS;
}

function getStatusTone(autoscaler: Autoscaler): StatusTone {
  if (!autoscaler.enabled) return 'off';
  if (!autoscaler.last_contact) return 'bad';
  const timeSinceContact = Date.now() / 1000 - autoscaler.last_contact;
  if (timeSinceContact < 120) return 'ok';
  return timeSinceContact < 300 ? 'warn' : 'bad';
}

function getStatusLabel(autoscaler: Autoscaler): string {
  const tone = getStatusTone(autoscaler);
  if (tone === 'off') return t('admin.settings.autoscalers.status.disabled');
  if (!autoscaler.last_contact) return t('admin.settings.autoscalers.status.never');
  if (tone === 'ok') return t('admin.settings.autoscalers.status.healthy');
  return tone === 'warn'
    ? t('admin.settings.autoscalers.status.unstable')
    : t('admin.settings.autoscalers.status.offline');
}
</script>
