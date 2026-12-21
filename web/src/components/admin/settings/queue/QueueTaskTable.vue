<template>
  <div class="rounded-md border" data-testid="queue-task-table">
    <Table stacked compact>
      <TableHeader>
        <TableRow>
          <TableHead v-if="selectable" class="w-10">
            <Checkbox
              :checked="allSelected ? true : selectedIds.size > 0 ? 'indeterminate' : false"
              :disabled="selectionDisabled"
              :aria-label="$t('admin.settings.queue.select_all')"
              @update:checked="(checked: boolean | 'indeterminate') => emit('selectAll', checked === true)"
            />
          </TableHead>
          <TableHead class="w-[32%]">{{ $t('admin.settings.queue.task') }}</TableHead>
          <TableHead v-if="!hideReason">{{ reasonHeading }}</TableHead>
          <TableHead class="w-32">{{ timeHeading }}</TableHead>
          <TableHead class="w-22">
            <span class="sr-only">{{ $t('actions') }}</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow
          v-for="task in tasks"
          :key="task.id"
          class="relative has-[a[data-task-link]:focus-visible]:outline-2 has-[a[data-task-link]:focus-visible]:outline-ring"
          data-testid="queue-task-row"
        >
          <TableCell v-if="selectable" data-stacked="leading" class="relative z-10 w-10">
            <Checkbox
              :checked="selectedIds.has(task.id)"
              :disabled="selectionDisabled"
              :aria-label="$t('admin.settings.queue.select_task', { name: task.name })"
              @update:checked="(checked: boolean | 'indeterminate') => emit('select', task, checked === true)"
            />
          </TableCell>

          <TableCell data-stacked="title" class="max-w-0 min-w-0 max-md:max-w-none">
            <div class="min-w-0">
              <!-- Stretched over the row, so the row is the link -->
              <router-link
                v-if="task.pipeline_number"
                data-task-link
                :to="{
                  name: 'repo-pipeline',
                  params: { repoId: task.repo_id, pipelineId: task.pipeline_number, stepId: task.pid },
                }"
                class="block truncate font-medium focus-visible:outline-none after:absolute after:inset-0"
                :aria-label="$t('admin.settings.queue.view_task', { name: task.name })"
              >
                {{ task.name }}
              </router-link>
              <span v-else class="block truncate font-medium">{{ task.name }}</span>
              <span class="block truncate text-xs text-muted-foreground" :title="repoLine(task)">
                {{ repoLine(task) }}
              </span>
            </div>
          </TableCell>

          <TableCell v-if="!hideReason" data-stacked="meta" class="wrap-anywhere whitespace-normal">
            <router-link
              v-if="task.agent_id && agentExists(task)"
              :to="{ name: 'admin-agent-detail', params: { id: task.agent_id } }"
              class="entity-link relative z-10"
            >
              {{ task.agent_name }}
            </router-link>
            <span v-else-if="task.agent_name">{{ task.agent_name }}</span>
            <span v-else :class="{ 'text-status-failure': hasQueueCause(task) }">{{ reason(task) }}</span>
          </TableCell>

          <TableCell data-stacked="meta" class="tabular-nums whitespace-nowrap">
            {{ elapsed(task) }}
          </TableCell>

          <TableCell data-stacked="trailing" class="relative z-10 w-22 text-right">
            <div class="flex items-center justify-end gap-1">
              <Popover>
                <PopoverTrigger as-child>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    class="size-8 text-muted-foreground"
                    :title="$t('admin.settings.queue.details')"
                    :aria-label="$t('admin.settings.queue.show_details', { name: task.name })"
                  >
                    <Icon name="ph:info" class="size-4" />
                  </Button>
                </PopoverTrigger>
                <PopoverContent align="end" class="w-auto max-w-[calc(100vw-2rem)] space-y-2 text-sm">
                  <p v-if="task.pipeline_created" class="text-muted-foreground">
                    {{ $t('admin.settings.queue.created') }} {{ timeAgo(task.pipeline_created * 1000) }}
                  </p>
                  <ul class="space-y-0.5 font-mono text-xs">
                    <li v-for="label in formatLabels(task.labels)" :key="label" class="wrap-anywhere">{{ label }}</li>
                  </ul>
                </PopoverContent>
              </Popover>
              <RowActions
                v-if="cancelable"
                :name="task.name"
                :actions="[]"
                :inline="{
                  label: $t('admin.settings.queue.cancel_task'),
                  icon: 'close',
                  loading: cancelingTaskId === task.id,
                  onSelect: () => emit('cancel', task),
                }"
              />
            </div>
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import RowActions from '~/components/layout/RowActions.vue';
import { Button } from '~/components/ui/button';
import { Checkbox } from '~/components/ui/checkbox';
import { Popover, PopoverContent, PopoverTrigger } from '~/components/ui/popover';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '~/components/ui/table';
import { formatLabels, hasQueueCause, queueTaskRepo } from '~/lib/queue';
import type { QueueTask } from '~/lib/queue';
import { useI18n } from 'vue-i18n';

withDefaults(
  defineProps<{
    tasks: QueueTask[];
    timeHeading: string;
    reasonHeading: string;
    reason: (task: QueueTask) => string;
    // The list is about one cause, so naming it again on every row adds nothing.
    hideReason?: boolean;
    elapsed: (task: QueueTask) => string;
    timeAgo: (timestamp: number) => string;
    agentExists: (task: QueueTask) => boolean;
    cancelable?: boolean;
    cancelingTaskId?: string;
    selectable?: boolean;
    selectionDisabled?: boolean;
    selectedIds?: Set<string>;
    allSelected?: boolean;
  }>(),
  {
    hideReason: false,
    cancelable: false,
    cancelingTaskId: undefined,
    selectable: false,
    selectionDisabled: false,
    selectedIds: () => new Set<string>(),
    allSelected: false,
  },
);

const emit = defineEmits<{
  cancel: [task: QueueTask];
  select: [task: QueueTask, selected: boolean];
  selectAll: [selected: boolean];
}>();

const { t } = useI18n();

function repoLine(task: QueueTask): string {
  const repo = queueTaskRepo(task);
  return task.pipeline_number ? t('admin.settings.queue.pipeline_ref', { repo, number: task.pipeline_number }) : repo;
}
</script>
