<template>
  <NotFound
    v-if="notFound"
    :title="$t('not_found.autoscaler_title')"
    :description="$t('not_found.autoscaler_description')"
    :back-to="{ name: 'autoscalers' }"
    :back-label="$t('not_found.back_autoscalers')"
  />
  <div v-else-if="loadError" class="w-full p-4">
    <ErrorState page :error="loadError" @retry="loadAutoscaler" />
  </div>
  <PageSkeleton v-else-if="!autoscaler" />
  <Scaffold
    v-else
    :go-back="goBack"
    fluid-content
    :description="$t('admin.settings.autoscalers.detail_id', { id: autoscaler.id })"
  >
    <template #breadcrumb>
      <PageBreadcrumb :items="[{ label: $t('admin.settings.autoscalers.autoscalers'), to: { name: 'autoscalers' } }]" />
    </template>
    <template #title>
      <span class="min-w-0 truncate" :title="autoscaler.name">{{ autoscaler.name }}</span>
    </template>

    <div class="flex h-full min-h-0 w-full min-w-0 flex-1 flex-col gap-4 p-4">
      <Tabs v-model="activeTab" class="flex-1 min-h-0 flex flex-col">
        <TabsList>
          <TabsTrigger value="info">{{ $t('admin.settings.autoscalers.tab_info') }}</TabsTrigger>
          <TabsTrigger value="logs">{{ $t('admin.settings.autoscalers.tab_logs') }}</TabsTrigger>
        </TabsList>

        <TabsContent value="info" class="flex-1 overflow-auto">
          <Card>
            <dl class="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-2 text-sm">
              <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.detail_provider') }}</dt>
              <dd>{{ autoscaler.provider }}</dd>
              <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.detail_instance_type') }}</dt>
              <dd>{{ autoscaler.instance_type }}</dd>
              <template v-if="autoscaler.region">
                <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.detail_region') }}</dt>
                <dd>{{ autoscaler.region }}</dd>
              </template>
              <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.version.label') }}</dt>
              <dd>{{ autoscaler.version }}</dd>
              <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.detail_active_agents') }}</dt>
              <dd>{{ autoscaler.active_agents }}</dd>
              <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.detail_pending_agents') }}</dt>
              <dd>{{ autoscaler.pending_agents }}</dd>
              <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.min_agents.name') }}</dt>
              <dd>{{ autoscaler.min_agents }}</dd>
              <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.max_agents.name') }}</dt>
              <dd>{{ autoscaler.max_agents }}</dd>
              <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.workflows_per_agent_short') }}</dt>
              <dd>{{ autoscaler.workflows_per_agent }}</dd>
              <template v-if="autoscaler.limit_cpu_quota">
                <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.detail_cpu_limit') }}</dt>
                <dd>{{ autoscaler.limit_cpu_quota }}</dd>
              </template>
              <template v-if="autoscaler.limit_mem">
                <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.detail_memory_limit') }}</dt>
                <dd>{{ autoscaler.limit_mem }}</dd>
              </template>
              <template v-if="autoscaler.agent_labels && Object.keys(autoscaler.agent_labels).length > 0">
                <dt class="text-muted-foreground">{{ $t('admin.settings.autoscalers.detail_agent_labels') }}</dt>
                <dd class="flex flex-wrap gap-1">
                  <code v-for="(value, key) in autoscaler.agent_labels" :key="key" class="text-xs">{{
                    `${key}=${value}`
                  }}</code>
                </dd>
              </template>
            </dl>
          </Card>
        </TabsContent>

        <TabsContent value="logs" class="flex-1 min-h-0">
          <ProcLogViewer source="autoscaler" :source-id="id" />
        </TabsContent>
      </Tabs>
    </div>
  </Scaffold>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';

import ErrorState from '~/components/layout/ErrorState.vue';
import PageSkeleton from '~/components/layout/PageSkeleton.vue';
import PageBreadcrumb from '~/components/layout/scaffold/PageBreadcrumb.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import ProcLogViewer from '~/components/log/ProcLogViewer.vue';
import { Card } from '~/components/ui/card';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '~/components/ui/tabs';
import useApiClient from '~/compositions/useApiClient';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useRouteBack } from '~/compositions/useRouteBack';
import { isNotFoundError } from '~/lib/api/error-title';
import type { Autoscaler } from '~/lib/api/types/autoscaler';
import NotFound from '~/views/NotFound.vue';

const route = useRoute();
const { t } = useI18n();
const apiClient = useApiClient();
const id = Number(route.params.id);

const activeTab = ref<'info' | 'logs'>('info');
const autoscaler = ref<Autoscaler | null>(null);
const loadError = ref<unknown>();
const notFound = computed(() => Number.isNaN(id) || isNotFoundError(loadError.value));

async function loadAutoscaler() {
  loadError.value = undefined;
  if (Number.isNaN(id)) {
    return;
  }
  try {
    autoscaler.value = await apiClient.getAutoscaler(id, { silent: true });
  } catch (error) {
    loadError.value = error;
  }
}

onMounted(loadAutoscaler);

const goBack = useRouteBack({ name: 'autoscalers' });

useCrowTitle(computed(() => [autoscaler.value?.name ?? t('loading'), t('admin.settings.autoscalers.autoscalers')]));
</script>
