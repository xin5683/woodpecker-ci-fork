<template>
  <!-- Filter controls -->
  <div v-if="props.agents" class="mb-4">
    <ListToolbar
      v-model:search="searchQuery"
      :disabled="!!props.error && isEmpty"
      :search-placeholder="$t('admin.settings.agents.search')"
      :filter-count="selectedPlatforms.length + selectedBackends.length"
      @clear-filters="clearFilters"
    >
      <template #filters>
        <!-- Platform filter (center) -->
        <DropdownMenu :modal="false">
          <DropdownMenuTrigger as-child>
            <Button variant="outline" size="sm" :class="filterButtonClass(selectedPlatforms.length > 0)">
              <Icon name="filter" class="mr-2 h-4 w-4" />
              <span v-if="selectedPlatforms.length === 0">{{ $t('admin.settings.agents.filter_platform') }}</span>
              <span v-else class="max-w-[120px] truncate">{{ selectedPlatforms.join(', ') }}</span>
              <template v-if="selectedPlatforms.length > 0">
                <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                <span class="mx-2" aria-hidden="true">|</span>
                <UiBadge variant="secondary" class="rounded-sm px-1 font-normal">
                  {{ selectedPlatforms.length }}
                </UiBadge>
              </template>
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent class="w-[200px]" align="start">
            <DropdownMenuCheckboxItem
              v-for="option in platformOptions"
              :key="option.value"
              :model-value="selectedPlatforms.includes(option.value)"
              @update:model-value="(checked) => togglePlatform(option.value, !!checked)"
            >
              {{ option.text }}
            </DropdownMenuCheckboxItem>
            <template v-if="selectedPlatforms.length > 0">
              <DropdownMenuSeparator />
              <DropdownMenuItem @click="clearPlatforms">
                {{ $t('admin.settings.agents.clear_filter') }}
              </DropdownMenuItem>
            </template>
          </DropdownMenuContent>
        </DropdownMenu>

        <!-- Backend filter (center) -->
        <DropdownMenu :modal="false">
          <DropdownMenuTrigger as-child>
            <Button variant="outline" size="sm" :class="filterButtonClass(selectedBackends.length > 0)">
              <Icon name="filter" class="mr-2 h-4 w-4" />
              <span v-if="selectedBackends.length === 0">{{ $t('admin.settings.agents.filter_backend') }}</span>
              <span v-else class="max-w-[120px] truncate">{{ selectedBackends.join(', ') }}</span>
              <template v-if="selectedBackends.length > 0">
                <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                <span class="mx-2" aria-hidden="true">|</span>
                <UiBadge variant="secondary" class="rounded-sm px-1 font-normal">
                  {{ selectedBackends.length }}
                </UiBadge>
              </template>
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent class="w-[200px]" align="start">
            <DropdownMenuCheckboxItem
              v-for="option in backendOptions"
              :key="option.value"
              :model-value="selectedBackends.includes(option.value)"
              @update:model-value="(checked) => toggleBackend(option.value, !!checked)"
            >
              {{ option.text }}
            </DropdownMenuCheckboxItem>
            <template v-if="selectedBackends.length > 0">
              <DropdownMenuSeparator />
              <DropdownMenuItem @click="clearBackends">
                {{ $t('admin.settings.agents.clear_filter') }}
              </DropdownMenuItem>
            </template>
          </DropdownMenuContent>
        </DropdownMenu>
      </template>
      <template #view>
        <!-- Compact table or cards -->
        <Tabs v-if="!props.groupByHost" v-model="viewMode" class="max-md:hidden" data-testid="agent-view-toggle">
          <TabsList segmented :aria-label="$t('admin.settings.agents.view')">
            <TabsTrigger segmented value="cards" class="py-0.5">
              <Icon name="agent" class="mr-2 h-4 w-4" />
              {{ $t('admin.settings.agents.view_cards') }}
            </TabsTrigger>
            <TabsTrigger segmented value="table" class="py-0.5">
              <PhRows class="mr-2 h-4 w-4" />
              {{ $t('admin.settings.agents.view_table') }}
            </TabsTrigger>
          </TabsList>
        </Tabs>

        <!-- Group by host toggle (right) -->
        <Button
          v-if="showGroupToggle"
          variant="outline"
          size="sm"
          :class="filterButtonClass(!!props.groupByHost)"
          :aria-pressed="props.groupByHost"
          data-testid="agent-group-by-host"
          @click="$emit('update:groupByHost', !props.groupByHost)"
        >
          <Icon name="ph:arrows-in-line-vertical" class="mr-2 h-4 w-4" />
          {{ $t('admin.settings.agents.group_by_host') }}
        </Button>

        <!-- Table columns sort from their headers, cards and groups have none. -->
        <SortMenu
          :class="{ 'md:hidden': sortsFromHeaders }"
          :model-value="sortBy"
          :options="sortOptions"
          :descending="sortReverse"
          @update:model-value="updateSort"
          @update:descending="updateSortOrder"
        />
      </template>
    </ListToolbar>
  </div>

  <PageState
    :loading="props.loading"
    :error="props.error"
    :empty="isEmpty"
    :error-title="$t('admin.settings.agents.load_failed')"
    @retry="$emit('retry')"
  >
    <template #skeleton>
      <ListSkeleton v-if="!props.groupByHost && viewMode === 'table'" :rows="3" />
      <div v-else class="space-y-3"><AgentCardSkeleton v-for="i in 3" :key="`skeleton-${i}`" /></div>
    </template>
    <template #empty>
      <ZeroResults v-if="filtering" @clear="clearFilters" />
      <EmptyState v-else icon="agent" :title="$t('admin.settings.agents.none')">
        <slot name="empty-action" />
      </EmptyState>
    </template>

    <div class="relative">
      <!-- Grouped by host -->
      <div
        v-if="props.groupByHost && props.hosts"
        class="space-y-6 transition-opacity duration-200"
        :class="{ 'opacity-60': props.loading }"
      >
        <AgentHostGroup
          v-for="host in displayedHosts"
          :key="host.id"
          :host="host"
          :open="isHostOpen(host.id)"
          @update:open="setHostOpen(host.id, $event)"
        >
          <AgentCard
            v-for="agent in host.members"
            :key="agent.id"
            :agent="agent"
            in-host-group
            :can-manage="canManage(agent)"
            :is-deleting="props.isDeleting"
            @edit="$emit('edit', agent)"
            @delete="$emit('delete', agent)"
          />
        </AgentHostGroup>

        <section v-if="displayedUnshared.length > 0" class="space-y-3" data-testid="agent-unshared">
          <h3 v-if="displayedHosts.length > 0" class="text-sm font-semibold text-muted-foreground">
            {{ $t('admin.settings.agents.host_none') }}
          </h3>
          <AgentCard
            v-for="agent in displayedUnshared"
            :key="agent.id"
            :agent="agent"
            :can-manage="canManage(agent)"
            :is-deleting="props.isDeleting"
            @edit="$emit('edit', agent)"
            @delete="$emit('delete', agent)"
          />
        </section>
      </div>

      <AgentTable
        v-else-if="!props.groupByHost && viewMode === 'table'"
        class="transition-opacity duration-200"
        :class="{ 'opacity-60': props.loading }"
        :agents="displayedAgents"
        :can-manage="canManage"
        :is-deleting="props.isDeleting"
        :sort="sortBy"
        :sort-descending="sortReverse"
        @edit="$emit('edit', $event)"
        @delete="$emit('delete', $event)"
        @sort="toggleSort"
      />

      <div
        v-else-if="!props.groupByHost"
        class="space-y-3 transition-opacity duration-200"
        :class="{ 'opacity-60': props.loading }"
      >
        <AgentCard
          v-for="agent in displayedAgents"
          :key="agent.id"
          :agent="agent"
          :can-manage="canManage(agent)"
          :is-deleting="props.isDeleting"
          @edit="$emit('edit', agent)"
          @delete="$emit('delete', agent)"
        />
      </div>

      <div v-else class="space-y-3">
        <AgentCardSkeleton v-for="i in 3" :key="`skeleton-${i}`" />
      </div>

      <!-- Pagination -->
      <Pagination
        v-if="!props.groupByHost && displayedAgents.length > 0"
        :current-page="props.currentPage"
        :total-pages="totalPages"
        :has-more="props.hasMore"
        :is-jumping-to-last="props.isJumpingToLast"
        @update:current-page="$emit('update:current-page', $event)"
        @jump-to-last="$emit('jumpToLast')"
      />
    </div>
  </PageState>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useLocalStorage, watchDebounced } from '@vueuse/core';
import { PhRows } from '@phosphor-icons/vue';

import AgentCard from '~/components/agent/AgentCard.vue';
import AgentCardSkeleton from '~/components/agent/AgentCardSkeleton.vue';
import ListSkeleton from '~/components/layout/ListSkeleton.vue';
import ZeroResults from '~/components/layout/ZeroResults.vue';
import SortMenu from '~/components/layout/SortMenu.vue';
import AgentHostGroup from '~/components/agent/AgentHostGroup.vue';
import AgentTable from '~/components/agent/AgentTable.vue';
import Icon from '~/components/atomic/Icon.vue';
import Pagination from '~/components/atomic/Pagination.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import PageState from '~/components/layout/PageState.vue';
import { Badge as UiBadge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '~/components/ui/tabs';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import useConfig from '~/compositions/useConfig';
import { getAgentCompatibility, getAgentStatusTone } from '~/lib/agent-utils';
import type { Agent, AgentHost, AgentHosts } from '~/lib/api/types';
import { filterButtonClass } from '~/lib/utils';
import type { SelectOption } from '~/components/form/form.types';

const props = defineProps<{
  agents: Agent[];
  isDeleting: boolean;
  loading: boolean;
  error?: unknown;
  isAdmin?: boolean;
  userOrgId?: number;
  agentFilters: {
    search: string;
    platform: string;
    backend: string;
    sort: string;
    order: string;
  };
  currentPage: number;
  hasMore?: boolean;
  isJumpingToLast?: boolean;
  groupByHost?: boolean;
  // hosts lists all agents grouped by host, loaded while groupByHost is on.
  hosts?: AgentHosts | null;
}>();

const emit = defineEmits<{
  edit: [agent: Agent];
  delete: [agent: Agent];
  retry: [];
  filtersChanged: [];
  'update:current-page': [page: number];
  jumpToLast: [];
  updateFilters: [filters: { search?: string; platform?: string; backend?: string; sort?: string; order?: string }];
  'update:groupByHost': [value: boolean];
}>();

const { t } = useI18n();
const config = useConfig();

const viewMode = useLocalStorage<'cards' | 'table'>('crow:agents-view', 'table');
const sortsFromHeaders = computed(() => !props.groupByHost && viewMode.value === 'table');

function canManage(agent: Agent): boolean {
  return !!props.isAdmin || (props.userOrgId !== undefined && !!agent.org_ids?.includes(props.userOrgId));
}

// Local search state for immediate UI updates without losing focus
const localSearchQuery = ref(props.agentFilters.search);

// Sync local search with prop when it changes externally (e.g., clear filters)
watch(
  () => props.agentFilters.search,
  (newValue) => {
    if (newValue !== localSearchQuery.value) {
      localSearchQuery.value = newValue;
    }
  },
);

// Debounced search to avoid losing focus while typing
watchDebounced(
  localSearchQuery,
  (newValue) => {
    emit('updateFilters', { search: newValue });
    emit('filtersChanged');
  },
  { debounce: 300 },
);

// Computed for template binding
const searchQuery = computed({
  get: () => localSearchQuery.value,
  set: (value: string) => {
    localSearchQuery.value = value;
  },
});

// Multi-select platform filter (client-side only, not synced to parent)
const selectedPlatforms = ref<string[]>([]);

// Multi-select backend filter (client-side only, not synced to parent)
const selectedBackends = ref<string[]>([]);

function togglePlatform(value: string, checked: boolean) {
  if (checked) {
    selectedPlatforms.value = [...selectedPlatforms.value, value];
  } else {
    selectedPlatforms.value = selectedPlatforms.value.filter((p) => p !== value);
  }
}

function toggleBackend(value: string, checked: boolean) {
  if (checked) {
    selectedBackends.value = [...selectedBackends.value, value];
  } else {
    selectedBackends.value = selectedBackends.value.filter((b) => b !== value);
  }
}

function clearPlatforms() {
  selectedPlatforms.value = [];
}

function clearFilters() {
  searchQuery.value = '';
  clearPlatforms();
  clearBackends();
}

function clearBackends() {
  selectedBackends.value = [];
}

const sortBy = computed(() => props.agentFilters.sort);
const sortReverse = computed(() => props.agentFilters.order === 'desc');

function updateSort(value: string | number | boolean | bigint | Record<string, any> | null) {
  if (typeof value === 'string') {
    emit('updateFilters', { sort: value });
    emit('filtersChanged');
  }
}

function updateSortOrder(descending: boolean) {
  emit('updateFilters', { order: descending ? 'desc' : 'asc' });
  emit('filtersChanged');
}

function toggleSort(column: string) {
  emit('updateFilters', { sort: column, order: column === sortBy.value && !sortReverse.value ? 'desc' : 'asc' });
  emit('filtersChanged');
}

// listedAgents are the agents the filter options come from: every agent while
// grouped by host, the current page otherwise.
const listedAgents = computed<Agent[]>(() =>
  props.groupByHost && props.hosts
    ? [...props.hosts.hosts.flatMap((host) => host.members), ...props.hosts.unshared]
    : (props.agents ?? []),
);

// Compute available options from agents
const platformOptions = computed<SelectOption[]>(() => {
  const platforms = new Set<string>();
  listedAgents.value.forEach((agent) => {
    if (agent.platform) {
      platforms.add(agent.platform);
    }
  });

  const options: SelectOption[] = [];
  [...platforms].toSorted().forEach((platform: string) => {
    options.push({ value: platform, text: platform });
  });
  return options;
});

const backendOptions = computed<SelectOption[]>(() => {
  const backends = new Set<string>();
  listedAgents.value.forEach((agent) => {
    if (agent.backend) {
      backends.add(agent.backend);
    }
  });

  const options: SelectOption[] = [];
  [...backends].toSorted().forEach((backend: string) => {
    options.push({ value: backend, text: backend });
  });
  return options;
});

// Sort options - all are now server-side
const sortOptions = computed<SelectOption[]>(() => [
  { value: 'status', text: t('admin.settings.agents.sort.status') },
  { value: 'id', text: t('admin.settings.agents.sort.id') },
  { value: 'name', text: t('admin.settings.agents.sort.name') },
  { value: 'platform', text: t('admin.settings.agents.sort.platform') },
  { value: 'backend', text: t('admin.settings.agents.sort.backend') },
  { value: 'last_contact', text: t('admin.settings.agents.sort.last_contact') },
  { value: 'capacity', text: t('admin.settings.agents.sort.capacity') },
]);

// matchesFilters applies the client-side multi-select filters.
function matchesFilters(agent: Agent): boolean {
  if (selectedPlatforms.value.length > 0 && !(agent.platform && selectedPlatforms.value.includes(agent.platform))) {
    return false;
  }
  return !(selectedBackends.value.length > 0 && !(agent.backend && selectedBackends.value.includes(agent.backend)));
}

// Grouping only helps once some agent shares a host, so the toggle stays
// hidden until then, unless grouping is already on.
const showGroupToggle = computed(() => props.groupByHost || !!props.agents?.some((agent) => agent.host));

const displayedHosts = computed<AgentHost[]>(() =>
  (props.hosts?.hosts ?? [])
    .map((host) => ({ ...host, members: host.members.filter(matchesFilters) }))
    .filter((host) => host.members.length > 0),
);
const displayedUnshared = computed(() => (props.hosts?.unshared ?? []).filter(matchesFilters));

// Host groups start folded and remember being opened. Searching or filtering
// opens them all to show the agents found, until closed again.
const openHosts = useLocalStorage<string[]>('crow-agents-open-hosts', []);
const closedWhileFiltering = ref<string[]>([]);
const filtering = computed(
  () => props.agentFilters.search !== '' || selectedPlatforms.value.length > 0 || selectedBackends.value.length > 0,
);
watch(
  [() => props.agentFilters.search, selectedPlatforms, selectedBackends],
  () => {
    closedWhileFiltering.value = [];
  },
  { deep: true },
);
function isHostOpen(id: string): boolean {
  return filtering.value ? !closedWhileFiltering.value.includes(id) : openHosts.value.includes(id);
}
function setHostOpen(id: string, open: boolean) {
  const list = filtering.value ? closedWhileFiltering : openHosts;
  const add = filtering.value ? !open : open;
  const rest = list.value.filter((h) => h !== id);
  list.value = add ? [...rest, id] : rest;
}

// How much an agent needs an operator's attention, lowest first.
function agentAttentionRank(agent: Agent): number {
  const tone = getAgentStatusTone(agent);
  const compatibility = getAgentCompatibility(agent, config.version, config.agentProtocol);
  if (tone === 'bad' || compatibility === 'incompatible') return 0;
  return tone === 'warn' || compatibility === 'outdated' ? 1 : 2;
}

// Sorting is server-side and multi-select filters are client-side. The status sort
// leads with the agents that need attention.
const displayedAgents = computed(() => {
  const agents = (props.agents ?? []).filter(matchesFilters);
  return sortBy.value === 'status' && !sortReverse.value
    ? agents.toSorted((a, b) => agentAttentionRank(a) - agentAttentionRank(b))
    : agents;
});

const isEmpty = computed(() =>
  props.groupByHost && props.hosts
    ? displayedHosts.value.length === 0 && displayedUnshared.value.length === 0
    : displayedAgents.value.length === 0,
);

// Calculate total pages for pagination
// Since we don't know the total count upfront, we estimate based on hasMore
// If hasMore is true, show current page + 1, otherwise current page is the last
const totalPages = computed(() => {
  if (props.hasMore) {
    return props.currentPage + 1;
  }
  return props.currentPage;
});
</script>
