<template>
  <!-- The look of the scaffold's page tabs. Those mark the active tab by route, which
       cannot tell these apart: they all stay on one route and differ by query. -->
  <nav :aria-label="$t('page_nav')" class="flex min-w-0 flex-auto gap-0 md:gap-1">
    <router-link
      v-for="tab in tabs"
      :key="tab.id"
      v-slot="{ href, navigate }"
      custom
      :to="{ query: tab.id === 'info' ? {} : { tab: tab.id } }"
    >
      <a
        :href="href"
        :class="[tabItemClass, { [tabItemActiveClass]: tab.id === active }]"
        :aria-current="tab.id === active ? 'page' : undefined"
        :data-testid="`agent-tab-${tab.id}`"
        @click="navigate"
      >
        <span :class="tabLabelClass">
          <span>{{ tab.title }}</span>
          <CountBadge v-if="tab.count" :value="tab.count" />
        </span>
      </a>
    </router-link>
  </nav>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import CountBadge from '~/components/atomic/CountBadge.vue';
import { tabItemActiveClass, tabItemClass, tabLabelClass } from '~/components/ui/tabs';

export type AgentDetailTab = 'info' | 'tasks' | 'logs';

const props = defineProps<{
  active: AgentDetailTab;
  tasksCount?: number;
}>();

const { t } = useI18n();

const tabs = computed<{ id: AgentDetailTab; title: string; count?: number }[]>(() => [
  { id: 'info', title: t('admin.settings.agents.tab_info') },
  { id: 'tasks', title: t('admin.settings.agents.tab_tasks'), count: props.tasksCount },
  { id: 'logs', title: t('admin.settings.agents.tab_logs') },
]);
</script>
