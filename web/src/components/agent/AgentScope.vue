<template>
  <span class="inline-flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1" data-testid="agent-scope">
    <UiBadge v-if="agent.owner_id === -1" variant="secondary" :title="$t('admin.settings.agents.type.system_desc')">
      {{ $t('admin.settings.agents.type.system') }}
    </UiBadge>
    <UiBadge v-else-if="orgs.length === 0" variant="secondary" :title="$t('admin.settings.agents.scope.global_desc')">
      {{ $t('admin.settings.agents.type.global') }}
    </UiBadge>
    <router-link
      v-for="org in orgs"
      :key="org.id"
      :to="`/orgs/${org.id}`"
      class="entity-link inline-flex min-w-0 items-center gap-1"
      :title="org.is_user ? $t('admin.settings.agents.scope.user') : $t('admin.settings.agents.scope.org')"
    >
      <Icon :name="org.is_user ? 'user' : 'org'" class="size-3.5 shrink-0 text-muted-foreground" />
      <span class="truncate">{{ org.name || `${$t('admin.settings.agents.org_prefix')} ${org.id}` }}</span>
    </router-link>
  </span>
</template>

<script lang="ts" setup>
import { computed } from 'vue';

import Icon from '~/components/atomic/Icon.vue';
import { Badge as UiBadge } from '~/components/ui/badge';
import { agentOrgs } from '~/lib/agent-utils';
import type { Agent } from '~/lib/api/types';

const props = defineProps<{
  agent: Agent;
}>();

const orgs = computed(() => agentOrgs(props.agent));
</script>
