<!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
<template>
  <NotFound
    v-if="notFound"
    :title="$t('not_found.repo_title')"
    :description="$t('not_found.repo_description')"
    :back-to="{ name: 'repos' }"
    :back-label="$t('not_found.back_repos')"
  />
  <Scaffold v-else-if="repo && repoPermissions && route.meta.repoHeader" enable-tabs fluid-content compact-title>
    <template #breadcrumb>
      <PageBreadcrumb
        :items="[
          {
            label: repo.owner,
            to: isAuthenticated ? { name: 'org', params: { orgId: repo.org_id } } : undefined,
          },
        ]"
      />
    </template>
    <template #title>
      <span class="min-w-0 truncate" :title="repo.name">{{ repo.name }}</span>
      <TooltipProvider>
        <Tooltip>
          <TooltipTrigger as-child>
            <Button
              variant="ghost"
              size="icon-sm"
              class="size-[24px] shrink-0 pointer-coarse:-my-2.5"
              :aria-label="`${$t('copy')}: ${repo.full_name}`"
              @click.stop="copyRepoSlug"
            >
              <Icon :name="isCopied() ? 'ph:check' : 'ph:copy'" class="h-3 w-3" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>
            <p>{{ isCopied() ? $t('copied') : $t('copy') }}</p>
          </TooltipContent>
        </Tooltip>
      </TooltipProvider>
    </template>
    <template #headerActions>
      <IconButton :href="repo.forge_url" :title="$t('repo.open_in_forge')" :icon="forgeIcon" class="forge h-8 w-8" />
      <IconButton
        v-if="repoPermissions.admin"
        :to="{ name: 'repo-settings-secrets' }"
        :title="$t('secrets.secrets')"
        icon="secret"
      />
      <IconButton
        v-if="isAuthenticated && !repoPermissions.admin && repoPermissions.pull"
        :to="{ name: 'repo-settings-notifications' }"
        :title="$t('repo.watch.your_watches')"
        icon="ph:bell"
      />
      <IconButton
        v-if="repoPermissions.admin"
        :to="{ name: 'repo-settings' }"
        :title="$t('settings')"
        icon="settings"
      />
    </template>
    <template v-if="showFilterBar || repoPermissions.push" #toolbar>
      <ListToolbar
        :search="showFilterBar ? searchQuery : undefined"
        :search-placeholder="$t('list_rows.search_pipelines')"
        :filter-count="activeFilterCount"
        :chips="filterChips"
        @update:search="searchQuery = $event"
        @clear-filters="clearAllFilters"
        @remove-chip="removeFilterChip"
      >
        <template v-if="showFilterBar && route.name === 'repo'" #quick>
          <PipelineQuickActions v-model:status="statusFilter" v-model:events="selectedEvents" />
        </template>
        <template v-if="showFilterBar" #filters>
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
              <Button
                variant="outline"
                size="sm"
                :class="filterButtonClass(!!statusFilter)"
                :aria-label="$t('list_rows.status_filter')"
              >
                <Icon name="filter" class="mr-2 size-4" />
                {{ $t('list_rows.status') }}
                <Badge v-if="statusFilter" variant="secondary" class="ml-2 rounded-sm px-1 font-normal">{{
                  statusLabels[statusFilter as keyof typeof statusLabels]
                }}</Badge>
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuLabel>{{ $t('list_rows.status_single') }}</DropdownMenuLabel>
              <DropdownMenuRadioGroup v-model="statusFilter">
                <DropdownMenuRadioItem value="">{{ $t('list_rows.all_statuses') }}</DropdownMenuRadioItem>
                <DropdownMenuRadioItem v-for="(label, status) in statusLabels" :key="status" :value="status">{{
                  label
                }}</DropdownMenuRadioItem>
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
          <WorkflowFilterPopover v-if="route.name === 'repo'" v-model="workflowFilter" :repo="repo" />
          <CronFilterPopover v-if="route.name === 'repo'" v-model="cronFilter" :repo="repo" />
          <!-- Event type filter (multi-select) -->
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(selectedEvents.length > 0)">
                <Icon name="filter" class="mr-2 h-4 w-4" />
                {{ $t('repo.pipeline.filter.event') }}
                <template v-if="selectedEvents.length > 0">
                  <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
                  <span class="mx-2" aria-hidden="true">|</span>
                  <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
                  <Badge variant="secondary" class="rounded-sm px-1 font-normal">
                    {{ selectedEvents.length }}
                  </Badge>
                </template>
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent class="w-[200px]" align="end">
              <DropdownMenuCheckboxItem
                v-for="event in eventTypes"
                :key="event"
                :model-value="selectedEvents.includes(event)"
                @update:model-value="(checked) => toggleEventFilter(event, checked)"
              >
                {{ webhookEventLabel(event, i18n.t) }}
              </DropdownMenuCheckboxItem>
              <template v-if="selectedEvents.length > 0">
                <DropdownMenuSeparator />
                <DropdownMenuItem @click="clearEventFilter">
                  {{ $t('clear_filters') }}
                </DropdownMenuItem>
              </template>
            </DropdownMenuContent>
          </DropdownMenu>

          <!-- Branch filter -->
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(!!branchFilter)">
                <Icon name="branch" class="mr-2 h-4 w-4" />
                {{ $t('repo.pipeline.filter.branch') }}
                <template v-if="branchFilter">
                  <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
                  <span class="mx-2" aria-hidden="true">|</span>
                  <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
                  <Badge variant="secondary" class="rounded-sm px-1 font-normal max-w-[100px] truncate">
                    {{ branchFilterLabel }}
                  </Badge>
                </template>
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent class="w-[220px] max-h-[300px] overflow-y-auto" align="end">
              <DropdownMenuRadioGroup v-model="branchFilter">
                <DropdownMenuRadioItem value="">
                  {{ $t('repo.pipeline.filter.all_branches') }}
                </DropdownMenuRadioItem>
                <DropdownMenuSeparator v-if="branches.length > 0" />
                <DropdownMenuRadioItem v-for="branch in branches" :key="branch" :value="branch">
                  {{ branch }}
                </DropdownMenuRadioItem>
                <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
                <template v-if="pullRequests.length > 0">
                  <DropdownMenuSeparator />
                  <DropdownMenuRadioItem
                    v-for="pr in pullRequests"
                    :key="`pr-${pr.index}`"
                    :value="`refs/pull/${pr.index}/head`"
                  >
                    PR #{{ pr.index }}
                  </DropdownMenuRadioItem>
                </template>
                <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>

          <!-- Date range filter -->
          <Popover>
            <PopoverTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(hasDateFilter)">
                <Icon name="ph:calendar" class="mr-2 h-4 w-4" />
                {{ $t('repo.pipeline.filter.date_range') }}
                <template v-if="hasDateFilter">
                  <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
                  <span class="mx-2" aria-hidden="true">|</span>
                  <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
                  <Badge variant="secondary" class="rounded-sm px-1 font-normal">
                    {{ dateRangeLabel }}
                  </Badge>
                </template>
              </Button>
            </PopoverTrigger>
            <PopoverContent class="w-auto p-3" align="end">
              <div class="space-y-2.5">
                <div class="space-y-1.5">
                  <Label class="text-xs">{{ $t('repo.pipeline.filter.date_from') }}</Label>
                  <DatePicker
                    v-model="dateFrom"
                    :placeholder="$t('repo.pipeline.filter.date_from')"
                    class="h-9 text-sm"
                  />
                </div>
                <div class="space-y-1.5">
                  <Label class="text-xs">{{ $t('repo.pipeline.filter.date_to') }}</Label>
                  <DatePicker v-model="dateTo" :placeholder="$t('repo.pipeline.filter.date_to')" class="h-9 text-sm" />
                </div>
                <div class="flex gap-2 pt-1">
                  <Button variant="outline" size="sm" class="flex-1 h-8" @click="clearDateFilter">
                    {{ $t('clear') }}
                  </Button>
                </div>
              </div>
            </PopoverContent>
          </Popover>
        </template>
        <template #actions>
          <PipelineFailingNotice
            v-if="showFilterBar && route.name === 'repo'"
            :repo="repo"
            :pipelines="pipelines"
            :filtered="activeFilterCount > 0 || !!searchQuery"
          />
          <Button
            v-if="
              repoPermissions.push &&
              (pipelines.length > 0 || isMultiselectMode) &&
              (route.name === 'repo' || route.name === 'repo-pipeline')
            "
            variant="outline"
            size="icon-sm"
            class="h-8 w-8 shrink-0"
            :title="isMultiselectMode ? $t('repo.pipeline.exit_multiselect') : $t('repo.pipeline.multiselect')"
            :aria-label="isMultiselectMode ? $t('repo.pipeline.exit_multiselect') : $t('repo.pipeline.multiselect')"
            @click="toggleMultiselectMode"
          >
            <Icon :name="isMultiselectMode ? 'close' : 'ph:check-square'" class="h-4 w-4" />
          </Button>
          <RunPipelineButton
            :repo="repo"
            :can-run="repoPermissions.push"
            :branch="branchFilter || repo.default_branch"
            @configure="showManualPipelinePopup = true"
          />
        </template>
      </ListToolbar>
    </template>
    <ManualPipelinePopup :open="showManualPipelinePopup" @close="showManualPipelinePopup = false" />
    <router-view />
  </Scaffold>
  <router-view v-else-if="repo && repoPermissions" />
  <Scaffold v-else-if="loadError">
    <template #breadcrumb>
      <PageBreadcrumb :items="[{ label: $t('repositories.title'), to: { name: 'repos' } }]" />
    </template>
    <template #title>{{ repo?.full_name ?? $t('page_state.repository', { repoId }) }}</template>
    <ErrorState :error="loadError" :title="$t('page_state.repo_load_failed', { repoId })" @retry="loadRepo" />
  </Scaffold>
  <template v-else>
    <h1 class="sr-only">
      {{
        route.params.pipelineId
          ? $t('repo.pipeline.pipeline', { pipelineId: route.params.pipelineId })
          : $t('page_state.repository', { repoId })
      }}
    </h1>
    <RepoPageSkeleton :repo="repo" aria-hidden="true" />
  </template>
</template>

<script lang="ts" setup>
import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';
import { usePipelineListQuery } from '~/components/repo/pipeline/usePipelineListQuery';
import { usePipelineStatusLabels } from '~/components/repo/pipeline/pipeline-status';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import { filterButtonClass } from '~/lib/utils';
import IconButton from '~/components/atomic/IconButton.vue';
import ManualPipelinePopup from '~/components/layout/popups/ManualPipelinePopup.vue';
import RepoPageSkeleton from '~/components/repo/RepoPageSkeleton.vue';
import CronFilterPopover from '~/components/repo/pipeline/CronFilterPopover.vue';
import PipelineFailingNotice from '~/components/repo/pipeline/PipelineFailingNotice.vue';
import PipelineQuickActions from '~/components/repo/pipeline/PipelineQuickActions.vue';
import RunPipelineButton from '~/components/repo/pipeline/RunPipelineButton.vue';
import WorkflowFilterPopover from '~/components/repo/pipeline/WorkflowFilterPopover.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import PageBreadcrumb from '~/components/layout/scaffold/PageBreadcrumb.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import { DatePicker } from '~/components/ui/date-picker';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import { Label } from '~/components/ui/label';
import { Popover, PopoverContent, PopoverTrigger } from '~/components/ui/popover';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';
import useApiClient from '~/compositions/useApiClient';
import useAuthentication from '~/compositions/useAuthentication';
import { useForgeStore } from '~/compositions/useForgeStore';
import { provide } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import useRepos from '~/compositions/useRepos';
import { isNotFoundError } from '~/lib/api/error-title';
import { webhookEventLabel } from '~/lib/event-label';
import type { Forge, Repo, RepoPermissions } from '~/lib/api/types';
import { WebhookEvents } from '~/lib/api/types';
import { usePipelineStore } from '~/store/pipelines';
import { useRepoStore } from '~/store/repos';
import NotFound from '~/views/NotFound.vue';
import type { Ref } from 'vue';
import { computed, onMounted, ref, toRef, provide as vueProvide, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';

const props = defineProps<{
  repoId: string;
}>();

const PR_REF_REGEX = /^refs\/pull\/(\d+)\/head$/;

const _repoId = toRef(props, 'repoId');
const repositoryId = computed(() => Number.parseInt(_repoId.value, 10));
const repoStore = useRepoStore();
const pipelineStore = usePipelineStore();
const apiClient = useApiClient();
const notifications = useNotifications();
const { isAuthenticated } = useAuthentication();
const route = useRoute();
const router = useRouter();
const i18n = useI18n();
const forgeStore = useForgeStore();
const { updateLastAccess } = useRepos();

const repo = repoStore.getRepo(repositoryId);
const repoPermissions = ref<RepoPermissions>();
const { isActive: isCopied, copy } = useActionFeedback();

async function copyRepoSlug() {
  if (!repo.value) return;
  await copy(repo.value.full_name);
}
const pipelines = pipelineStore.getRepoPipelines(repositoryId);
const isMultiselectMode = ref(false);
const showManualPipelinePopup = ref(false);
const pipelinesLoaded = ref(false);

// Search and filter state
const searchQuery = ref('');
const statusFilter = ref('');
const statusLabels = usePipelineStatusLabels();
const dateFrom = ref('');
const dateTo = ref('');
const selectedEvents = ref<string[]>([]);
const branchFilter = ref('');
const workflowFilter = ref<string[]>([]);
const cronFilter = ref<string[]>([]);
const hasDateFilter = computed(() => !!(dateFrom.value || dateTo.value));
const listQuery = usePipelineListQuery({
  search: searchQuery,
  status: statusFilter,
  event: selectedEvents,
  branch: branchFilter,
  from: dateFrom,
  to: dateTo,
  workflow: workflowFilter,
  cron: cronFilter,
});

// Branches and PRs for filters
const branches = ref<string[]>([]);
const pullRequests = ref<{ index: string; title: string }[]>([]);

// Event types for filter. Derived from the enum so the values stay identical to
// the ones the server validates the `event` query param against; a literal list
// drifted here before ('deploy' instead of 'deployment').
const eventTypes: string[] = Object.values(WebhookEvents);

const dateRangeLabel = computed(() => {
  if (dateFrom.value && dateTo.value) {
    return `${dateFrom.value} - ${dateTo.value}`;
  } else if (dateFrom.value) {
    return i18n.t('repo.pipeline.filter.from_date', { date: dateFrom.value });
  } else if (dateTo.value) {
    return i18n.t('repo.pipeline.filter.until_date', { date: dateTo.value });
  }
  return '';
});

const branchFilterLabel = computed(() => {
  if (!branchFilter.value) return '';
  // Check if it's a PR ref
  const prMatch = branchFilter.value.match(PR_REF_REGEX);
  if (prMatch) {
    return `PR #${prMatch[1]}`;
  }
  return branchFilter.value;
});

const activeFilterCount = computed(
  () =>
    (statusFilter.value ? 1 : 0) +
    selectedEvents.value.length +
    workflowFilter.value.length +
    cronFilter.value.length +
    (branchFilter.value ? 1 : 0) +
    (hasDateFilter.value ? 1 : 0),
);

// A repository without runs has nothing to filter, but a link can still carry a filter that has to stay clearable.
const showFilterBar = computed(
  () =>
    activeFilterCount.value > 0 ||
    !!searchQuery.value ||
    pipelines.value.length > 0 ||
    (!pipelinesLoaded.value && (repo.value?.last_pipeline_number ?? 0) > 0),
);

function toggleEventFilter(event: string, checked: boolean) {
  if (checked) {
    if (!selectedEvents.value.includes(event)) {
      selectedEvents.value = [...selectedEvents.value, event];
    }
  } else {
    selectedEvents.value = selectedEvents.value.filter((e) => e !== event);
  }
}

function clearEventFilter() {
  selectedEvents.value = [];
}

function clearDateFilter() {
  dateFrom.value = '';
  dateTo.value = '';
}

// Failed stays in the toolbar at every width, and the other quick statuses from 640px, so these say it only below that.
const QUICK_STATUS_CHIP_CLASS: Record<string, string | undefined> = {
  running: '@min-[640px]/toolbar:hidden',
  blocked: '@min-[640px]/toolbar:hidden',
};

const filterChips = computed(() => {
  const status = statusFilter.value;
  return [
    ...(status && status !== 'failure'
      ? [
          {
            id: 'status',
            label: i18n.t('list_rows.chip_status', {
              value: statusLabels.value[status as keyof typeof statusLabels.value] ?? status,
            }),
            class: QUICK_STATUS_CHIP_CLASS[status],
          },
        ]
      : []),
    ...selectedEvents.value.map((event) => ({
      id: `event:${event}`,
      label: i18n.t('list_rows.chip_event', { value: event }),
    })),
    ...(branchFilter.value
      ? [{ id: 'branch', label: i18n.t('list_rows.chip_branch', { value: branchFilter.value }) }]
      : []),
    ...workflowFilter.value.map((name) => ({
      id: `workflow:${name}`,
      label: i18n.t('list_rows.chip_workflow', { value: name }),
    })),
    ...cronFilter.value.map((name) => ({ id: `cron:${name}`, label: i18n.t('list_rows.chip_cron', { value: name }) })),
    ...(hasDateFilter.value ? [{ id: 'dates', label: i18n.t('list_rows.chip_dates') }] : []),
  ];
});

function removeFilterChip(id: string) {
  const separator = id.indexOf(':');
  const kind = separator < 0 ? id : id.slice(0, separator);
  const value = id.slice(separator + 1);
  if (kind === 'status') statusFilter.value = '';
  if (kind === 'branch') branchFilter.value = '';
  if (kind === 'event') selectedEvents.value = selectedEvents.value.filter((event) => event !== value);
  if (kind === 'workflow') workflowFilter.value = workflowFilter.value.filter((name) => name !== value);
  if (kind === 'cron') cronFilter.value = cronFilter.value.filter((name) => name !== value);
  if (kind === 'dates') {
    dateFrom.value = '';
    dateTo.value = '';
  }
}

function clearAllFilters() {
  searchQuery.value = '';
  statusFilter.value = '';
  selectedEvents.value = [];
  branchFilter.value = '';
  workflowFilter.value = [];
  cronFilter.value = [];
  clearDateFilter();
}

provide('repo', repo as Ref<Repo>); // can't be undefined because of v-if in template
provide('repo-permissions', repoPermissions as Ref<RepoPermissions>); // can't be undefined because of v-if in template
provide('repo-list-query', listQuery);
provide('pipelines', pipelines);
vueProvide('multiselect-mode', isMultiselectMode);
vueProvide('search-query', searchQuery);
vueProvide('date-from', dateFrom);
vueProvide('date-to', dateTo);
vueProvide('selected-events', selectedEvents);
vueProvide('branch-filter', branchFilter);
vueProvide('workflow-filter', workflowFilter);
vueProvide('cron-filter', cronFilter);
vueProvide('status-filter', statusFilter);
vueProvide('clear-list-filters', clearAllFilters);

function toggleMultiselectMode() {
  isMultiselectMode.value = !isMultiselectMode.value;
}

const forge = ref<Forge>();

// Map forge types to local icon names, with special handling for known instances
function getForgeIconName(f: Forge): IconNames {
  // Check for specific forge instances by URL
  if (f.url.toLowerCase().includes('codeberg')) {
    return 'codeberg';
  }
  if (f.url.toLowerCase().includes('codefloe')) {
    return 'codefloe';
  }
  // Fall back to forge type
  const typeToIcon: Record<string, IconNames> = {
    github: 'github',
    gitlab: 'gitlab',
    gitea: 'gitea',
    forgejo: 'forgejo',
    bitbucket: 'bitbucket',
    'bitbucket-dc': 'bitbucket',
    addon: 'repo',
  };
  return typeToIcon[f.type] || 'repo';
}

const forgeIcon = computed<IconNames>(() => {
  if (forge.value) {
    return getForgeIconName(forge.value);
  }
  return 'repo';
});

// Load forge as soon as repo.forge_id is available (works for cached repos too)
watch(
  () => repo.value?.forge_id,
  async (forgeId) => {
    if (forgeId && !forge.value) {
      forge.value = (await forgeStore.getForge(forgeId)).value;
    }
  },
  { immediate: true },
);

// Load branches/PRs as soon as repo.id is available
watch(
  () => repo.value?.id,
  async (repoId) => {
    if (repoId && branches.value.length === 0) {
      // Load branches and PRs in parallel
      const loadBranches = async () => {
        try {
          branches.value = await apiClient.getRepoBranches(repoId, { page: 1 }, { silent: true });
        } catch {
          branches.value = [];
        }
      };

      const loadPRs = async () => {
        if (repo.value?.pr_enabled && repo.value?.allow_pr) {
          try {
            const prs = await apiClient.getRepoPullRequests(repoId, { page: 1 }, { silent: true });
            pullRequests.value = prs.map((pr) => ({ index: pr.index, title: pr.title }));
          } catch {
            pullRequests.value = [];
          }
        }
      };

      void Promise.all([loadBranches(), loadPRs()]);
    }
  },
  { immediate: true },
);

const loadError = ref<unknown>();
const notFound = computed(() => Number.isNaN(repositoryId.value) || isNotFoundError(loadError.value));

async function loadRepo() {
  loadError.value = undefined;
  pipelinesLoaded.value = false;
  if (Number.isNaN(repositoryId.value)) {
    return;
  }

  try {
    repoPermissions.value = await apiClient.getRepoPermissions(repositoryId.value, { silent: true });
  } catch (error) {
    repoPermissions.value = undefined;
    loadError.value = error;
    return;
  }

  if (!repoPermissions.value.pull) {
    notifications.notify({
      type: 'error',
      title: i18n.t('notify_title_error'),
      text: i18n.t('repo.notify_text_not_allowed'),
    });
    // no access and not authenticated, redirect to login
    if (!isAuthenticated) {
      await router.replace({ name: 'login', query: { url: route.fullPath } });
      return;
    }
    await router.replace({ name: 'home' });
    return;
  }

  // Load repo and pipelines (watchers will handle forge/branches/PRs)
  try {
    await repoStore.loadRepo(repositoryId.value, { silent: true });
  } catch (error) {
    loadError.value = error;
    return;
  }

  // The pipeline list reports its own failure, so this one must not block the page.
  try {
    await pipelineStore.loadRepoPipelines(repositoryId.value);
    pipelinesLoaded.value = true;
  } catch {
    pipelinesLoaded.value = false;
  }

  updateLastAccess(repositoryId.value);
}

onMounted(() => {
  loadRepo();
});

watch([repositoryId], () => {
  if (route.name !== 'repo') listQuery.value = {};
  loadRepo();
});
</script>
