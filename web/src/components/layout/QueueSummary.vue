<template>
  <SidebarGroup class="px-2 py-0" data-testid="queue-summary">
    <SidebarGroupLabel>{{ $t('nav_queue') }}</SidebarGroupLabel>
    <SidebarMenu>
      <!-- An idle queue has nothing to click, so it says so in plain text and offers the recent runs instead. -->
      <li
        v-if="totalCount === 0"
        class="px-2 py-1.5 text-sm text-muted-foreground group-data-[collapsible=icon]:hidden"
        data-testid="queue-empty"
      >
        {{ $t('nav_queue_empty') }}
      </li>
      <SidebarMenuItem v-for="row in rows" :key="row.key">
        <SidebarMenuButton :tooltip="row.label" :is-active="isOpen" :data-testid="`queue-${row.key}`" @click="toggle">
          <Spinner v-if="row.key === 'running'" class="size-4 text-status-running" />
          <Icon v-else :name="row.icon" class="size-4" :class="row.color" />
          <span>{{ row.label }}</span>
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  </SidebarGroup>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue';
import { useI18n } from 'vue-i18n';

import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from '~/components/ui/sidebar';
import { Spinner } from '~/components/ui/spinner';
import usePipelineFeed from '~/compositions/usePipelineFeed';
import { useQueueCounts } from '~/compositions/useQueueCounts';

const { t } = useI18n();
const pipelineFeed = usePipelineFeed();
const { toggle, isOpen } = pipelineFeed;
const { runningCount, pendingCount, approvalCount, totalCount } = useQueueCounts();

interface QueueRow {
  key: string;
  label: string;
  icon: IconNames;
  color: string;
}

// The queue says what each number counts, and any of them opens the panel.
// With nothing in it, "Recent runs" is the way into the history instead.
const rows = computed<QueueRow[]>(() => {
  if (totalCount.value === 0) {
    return [
      {
        key: 'history',
        label: t('nav_queue_history'),
        icon: 'ph:clock-counter-clockwise',
        color: 'text-muted-foreground',
      },
    ];
  }
  const list: QueueRow[] = [];
  if (runningCount.value > 0)
    list.push({
      key: 'running',
      label: t('nav_queue_running', { count: runningCount.value }),
      icon: 'pipelines',
      color: '',
    });
  if (pendingCount.value > 0)
    list.push({
      key: 'pending',
      label: t('nav_queue_pending', { count: pendingCount.value }),
      icon: 'status-pending',
      color: 'text-status-warning',
    });
  if (approvalCount.value > 0)
    list.push({
      key: 'approval',
      label: t('nav_queue_approval', { count: approvalCount.value }),
      icon: 'ph:lock',
      color: 'text-status-warning',
    });
  return list;
});

onMounted(async () => {
  await pipelineFeed.load();
});
</script>
