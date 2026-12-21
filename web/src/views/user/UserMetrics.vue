<template>
  <Settings :title="$t('metrics.title')">
    <ListToolbar class="mb-4" :filter-count="filterCount" @clear-filters="clearToolbarFilters">
      <template #filters>
        <!-- Owner filter -->
        <DropdownMenu v-if="!showAllInstance && uniqueOwners.length > 1" :modal="false">
          <DropdownMenuTrigger as-child>
            <Button variant="outline" size="sm" :class="filterButtonClass(selectedOwners.length > 0)">
              <Icon name="user" class="mr-2 h-4 w-4" />
              {{ $t('owner') }}
              <template v-if="selectedOwners.length > 0">
                <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                <span class="mx-2" aria-hidden="true">|</span>
                <BadgeUI variant="secondary" class="rounded-sm px-1 font-normal">
                  {{ selectedOwners.length }}
                </BadgeUI>
              </template>
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent class="w-[200px]" align="start">
            <div class="max-h-[300px] overflow-y-auto">
              <DropdownMenuCheckboxItem
                v-for="owner in uniqueOwners"
                :key="owner"
                :model-value="selectedOwners.includes(owner)"
                @update:model-value="(value) => toggleOwnerFilter(owner, !!value)"
              >
                {{ owner }}
              </DropdownMenuCheckboxItem>
            </div>
            <template v-if="selectedOwners.length > 0">
              <DropdownMenuSeparator />
              <DropdownMenuItem @click="clearOwnerFilters">
                {{ $t('clear_filters') }}
              </DropdownMenuItem>
            </template>
          </DropdownMenuContent>
        </DropdownMenu>

        <!-- Repo filter -->
        <RepoFilter
          v-if="!showAllInstance && filteredRepos.length > 0"
          :repos="filteredRepos"
          :selected-repo-ids="selectedRepoIds"
          @update:selected-repo-ids="updateSelectedRepos"
        />

        <template v-if="!reposLoaded && !showAllInstance">
          <Skeleton class="h-8 w-[6.2rem]" data-testid="metrics-filter-skeleton" />
          <Skeleton class="h-8 w-[8.77rem]" data-testid="metrics-filter-skeleton" />
        </template>
      </template>
      <template #quick>
        <DateRangeFilter v-model="dateRange" default-preset="month" />
      </template>
      <template v-if="canSeeAll" #view>
        <div class="flex items-center gap-2">
          <Switch id="admin-scope" :checked="showAllInstance" @update:checked="toggleAdminScope" />
          <label for="admin-scope" class="text-sm cursor-pointer whitespace-nowrap">
            {{ $t('metrics.filter.show_all_instance') }}
          </label>
        </div>
      </template>
    </ListToolbar>

    <ErrorState
      v-if="loadError && !metrics"
      :title="$t('metrics.load_failed')"
      :error="loadError"
      :retrying="loading"
      @retry="loadMetrics"
    />

    <Tabs v-else v-model="activeTab" class="w-full">
      <TabsList>
        <TabsTrigger value="overview">
          {{ $t('metrics.tabs.overview') }}
        </TabsTrigger>
        <TabsTrigger value="charts">
          {{ $t('metrics.tabs.charts') }}
        </TabsTrigger>
        <TabsTrigger value="builder">
          {{ $t('metrics.tabs.builder') }}
        </TabsTrigger>
      </TabsList>

      <div v-if="!metrics" role="status" aria-busy="true">
        <span class="sr-only">{{ $t('loading') }}</span>
        <MetricsSkeleton />
      </div>

      <!-- Overview Tab Content -->
      <TabsContent v-if="metrics" value="overview">
        <MetricsOverview
          :class="{ 'opacity-60': loading }"
          :aria-busy="loading"
          :metrics="metrics"
          :previous="previousMetrics"
          :pipeline-trend="pipelineTrend"
          :duration-trend="durationTrend"
          :trend-failed="trendFailed"
          :bucket="bucket"
          :range="dateRange"
          :repos="scopedRepos"
          :instance-wide="showAllInstance && canSeeAll"
        />
      </TabsContent>

      <!-- Charts Tab Content -->
      <TabsContent v-if="metrics" value="charts" class="space-y-4">
        <MetricsTrends
          :class="{ 'opacity-60': loading }"
          :pipelines="pipelineTrend"
          :durations="durationTrend"
          :bucket="bucket"
          :range="dateRange"
          :failed="trendFailed"
        />
        <AdminMetricsCharts :class="{ 'opacity-60': loading }" :aria-busy="loading" :metrics="metrics" />
      </TabsContent>

      <!-- Chart Builder Tab Content -->
      <TabsContent v-if="metrics" value="builder">
        <ChartBuilder :date-range="dateRange" :repo-ids="scopedRepoIds" :show-all="showAllInstance && canSeeAll" />
      </TabsContent>
    </Tabs>
  </Settings>
</template>

<script lang="ts" setup>
import { useStorage } from '@vueuse/core';
import AdminMetricsCharts from '~/components/admin/AdminMetricsCharts.vue';
import Icon from '~/components/atomic/Icon.vue';
import { filterButtonClass } from '~/lib/utils';
import Settings from '~/components/layout/Settings.vue';
import ChartBuilder from '~/components/metrics/ChartBuilder.vue';
import DateRangeFilter from '~/components/metrics/DateRangeFilter.vue';
import { lastDays, previousWindow, trendBucket } from '~/components/metrics/metrics-health';
import MetricsOverview from '~/components/metrics/MetricsOverview.vue';
import MetricsTrends from '~/components/metrics/MetricsTrends.vue';
import RepoFilter from '~/components/metrics/RepoFilter.vue';
import { Badge as BadgeUI } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import { Switch } from '~/components/ui/switch';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '~/components/ui/tabs';
import useApiClient from '~/compositions/useApiClient';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import usePermissions from '~/compositions/usePermissions';
import type { MetricPoint, Metrics, MetricsFilter, Repo } from '~/lib/api/types';
import { computed, onMounted, ref, watch } from 'vue';

import ErrorState from '~/components/layout/ErrorState.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import MetricsSkeleton from '~/components/layout/MetricsSkeleton.vue';
import { Skeleton } from '~/components/ui/skeleton';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';

const apiClient = useApiClient();
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const { can } = usePermissions();
// Instance-wide metrics need metrics:all, which admins, operators and auditors hold.
const canSeeAll = computed(() => can('metrics:all'));

const DEFAULT_RANGE_DAYS = 30;

const metrics = ref<Metrics>();
const previousMetrics = ref<Metrics>();
const pipelineTrend = ref<MetricPoint[]>([]);
const durationTrend = ref<MetricPoint[]>([]);
const trendFailed = ref(false);
const loading = ref(true);
const loadError = ref<unknown>();
const userRepos = ref<Repo[]>([]);
const reposLoaded = ref(false);

// Persisted filter state
const showAllInstance = useStorage('crow:metrics-show-all', false);
const selectedRepoIds = useStorage<number[]>('crow:metrics-selected-repos', []);
const selectedOwners = useStorage<string[]>('crow:metrics-selected-owners', []);
const dateRange = ref<{ after?: number; before?: number }>(lastDays(DEFAULT_RANGE_DAYS));
const bucket = computed(() => trendBucket(dateRange.value));

// Get unique owners from user repos
const uniqueOwners = computed(() => {
  const owners = new Set(userRepos.value.map((r) => r.owner));
  return [...owners].toSorted();
});

// Filter repos by selected owners
const filteredRepos = computed(() => {
  if (selectedOwners.value.length === 0) {
    return userRepos.value;
  }
  return userRepos.value.filter((r) => selectedOwners.value.includes(r.owner));
});

// The repos behind the page: the picked ones, else those of the picked owners, else all.
const scopedRepoIds = computed(() => {
  if (selectedRepoIds.value.length > 0) return selectedRepoIds.value;
  return selectedOwners.value.length > 0 ? filteredRepos.value.map((r) => r.id) : [];
});

const scopedRepos = computed(() => {
  if (scopedRepoIds.value.length === 0) return userRepos.value;
  const ids = new Set(scopedRepoIds.value);
  return userRepos.value.filter((r) => ids.has(r.id));
});

function toggleOwnerFilter(owner: string, selected: boolean) {
  if (selected) {
    selectedOwners.value = [...selectedOwners.value, owner];
  } else {
    selectedOwners.value = selectedOwners.value.filter((o) => o !== owner);
  }
  // Clear repo selection if none of the selected repos belong to the remaining owners
  if (selectedOwners.value.length > 0) {
    const filteredRepoIds = filteredRepos.value.map((r) => r.id);
    selectedRepoIds.value = selectedRepoIds.value.filter((id) => filteredRepoIds.includes(id));
  }
  loadMetrics();
}

function clearOwnerFilters() {
  selectedOwners.value = [];
  loadMetrics();
}

const filterCount = computed(() => selectedOwners.value.length + selectedRepoIds.value.length);

function clearToolbarFilters() {
  selectedOwners.value = [];
  selectedRepoIds.value = [];
  loadMetrics();
}

const activeTab = computed({
  get: () => (route.query.tab as string) || 'overview',
  set: (value: string) => {
    router.push({ query: { ...route.query, tab: value } });
  },
});

function toggleAdminScope() {
  showAllInstance.value = !showAllInstance.value;
  loadMetrics();
}

function updateSelectedRepos(repoIds: number[]) {
  selectedRepoIds.value = repoIds;
  loadMetrics();
}

async function loadUserRepos() {
  try {
    userRepos.value = await apiClient.getActiveRepos();
  } catch {
    userRepos.value = [];
  } finally {
    reposLoaded.value = true;
  }
}

let latestLoad = 0;

async function loadMetrics() {
  latestLoad += 1;
  const thisLoad = latestLoad;
  loading.value = true;
  loadError.value = undefined;

  const scope: MetricsFilter = {};
  if (showAllInstance.value && canSeeAll.value) {
    scope.all = true;
  } else if (scopedRepoIds.value.length > 0) {
    scope.repos = scopedRepoIds.value.join(',');
  }
  const range = dateRange.value;
  const baseline = previousWindow(range);
  const trend = { ...range, ...scope, dimension: 'time', bucket: bucket.value } as const;

  try {
    const [current, previous, pipelines, durations] = await Promise.allSettled([
      apiClient.getMetrics({ ...range, ...scope }),
      baseline ? apiClient.getMetrics({ ...baseline, ...scope }) : Promise.resolve(undefined),
      apiClient.queryMetrics({ ...trend, metric: 'pipeline_count' }),
      apiClient.queryMetrics({ ...trend, metric: 'avg_build_time' }),
    ]);
    if (thisLoad !== latestLoad) return;

    if (current.status === 'rejected') {
      loadError.value = current.reason;
      metrics.value = undefined;
      return;
    }
    metrics.value = current.value;
    previousMetrics.value = previous.status === 'fulfilled' ? previous.value : undefined;
    trendFailed.value = pipelines.status === 'rejected' || durations.status === 'rejected';
    pipelineTrend.value = pipelines.status === 'fulfilled' ? pipelines.value.points : [];
    durationTrend.value = durations.status === 'fulfilled' ? durations.value.points : [];
  } finally {
    if (thisLoad === latestLoad) {
      loading.value = false;
    }
  }
}

// Watch for date range changes
watch(dateRange, () => {
  loadMetrics();
});

onMounted(async () => {
  await loadUserRepos();
  await loadMetrics();
});

useCrowTitle(computed(() => [t('metrics.title')]));
</script>
