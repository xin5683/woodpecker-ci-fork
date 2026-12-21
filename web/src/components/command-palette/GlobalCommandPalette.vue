<template>
  <CommandDialog v-model:open="isOpen">
    <template #default>
      <CommandInput :placeholder="$t('command_palette.search_placeholder')" />
      <p v-if="loading" role="status" class="px-4 py-2 text-sm text-muted-foreground">{{ $t('list_rows.loading') }}</p>
      <CommandList class="max-h-[min(480px,60dvh)]">
        <CommandEmpty>{{ $t('command_palette.no_results') }}</CommandEmpty>

        <!-- Go To section -->
        <CommandGroup :heading="$t('command_palette.go_to')">
          <CommandItem
            v-for="repo in displayedRepos"
            :key="`repo-${repo.id}`"
            :value="`goto-repo-${repo.full_name}`"
            @select="() => goToRepo(repo)"
          >
            <Icon name="repo" class="h-4 w-4 shrink-0" />
            <span>{{ repo.full_name }}</span>
          </CommandItem>
          <CommandItem
            v-for="org in displayedOrgs"
            :key="`org-${org.id}`"
            :value="`goto-org-${org.name}`"
            @select="() => goToOrg(org)"
          >
            <Icon name="org" class="h-4 w-4 shrink-0" />
            <span>{{ org.name }}</span>
          </CommandItem>
        </CommandGroup>

        <CommandGroup
          v-if="recentPipelines.length"
          :heading="searchTerm === '' ? $t('list_rows.recent_pipelines') : $t('command_palette.pipelines')"
        >
          <CommandItem
            v-for="(entry, index) in recentPipelines"
            :key="`${entry.repo.id}-${entry.pipeline.number}`"
            :class="{ hidden: searchTerm === '' && index >= 5 }"
            :value="`pipeline-${entry.repo.id}-${entry.pipeline.number}`"
            @select="goToPipeline(entry.repo, entry.pipeline.number)"
          >
            <PipelineStatusIcon :status="entry.pipeline.status" size="1rem" />
            <span class="min-w-0 flex-1">
              <span class="flex items-center gap-2 text-sm"
                ><span class="truncate">{{ entry.repo.full_name }}</span
                ><span class="ml-auto shrink-0 tabular-nums">{{ `#${entry.pipeline.number}` }}</span></span
              >
              <span class="flex items-center gap-2 text-xs text-muted-foreground"
                ><span class="shrink-0">{{ statusLabels[entry.pipeline.status] }}</span
                ><span class="truncate"
                  >{{ entry.pipeline.branch }} {{ entry.pipeline.title || entry.pipeline.message }}</span
                ></span
              >
            </span>
            <span class="sr-only">{{ pipelineSearchTerms(entry.pipeline.status) }}</span>
          </CommandItem>
        </CommandGroup>
        <CommandGroup :heading="$t('command_palette.go_to')">
          <CommandItem v-for="page in pages" :key="page.route" :value="page.route" @select="goToPage(page.route)">
            <Icon :name="page.icon" class="size-4" /><span>{{ page.label }}</span>
          </CommandItem>
        </CommandGroup>
        <!-- Actions section -->
        <CommandGroup :heading="$t('command_palette.actions')">
          <CommandItem
            v-for="command in commands"
            :key="command.id"
            :value="command.id"
            @select="() => executeCommand(command.id)"
          >
            <Icon :name="command.icon" class="h-4 w-4 shrink-0" />
            <span>{{ command.label }}</span>
          </CommandItem>
        </CommandGroup>
      </CommandList>
      <SearchStateWatcher @search-change="handleSearchChange" />
    </template>
  </CommandDialog>
</template>

<script setup lang="ts">
import { computed, defineComponent, h, onMounted, nextTick, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import Icon from '~/components/atomic/Icon.vue';
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  useCommand,
} from '~/components/ui/command';
import useApiClient from '~/compositions/useApiClient';
import { useCommandPalette } from '~/compositions/useCommandPalette';
import { useGlobalDialogs } from '~/compositions/useGlobalDialogs';
import { useTheme } from '~/compositions/useTheme';
import { pipelineSearchTerms, usePipelineStatusLabels } from '~/components/repo/pipeline/pipeline-status';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import usePermissions from '~/compositions/usePermissions';
import useAuthentication from '~/compositions/useAuthentication';
import type { Org, Repo, Pipeline } from '~/lib/api/types';
import { NAV_ICONS } from '~/lib/nav-icons';

// Helper component to watch search state changes
const SearchStateWatcher = defineComponent({
  emits: ['searchChange'],
  setup(_, { emit }) {
    const commandContext = useCommand();
    if (commandContext) {
      watch(
        [() => commandContext.filterState.search, () => commandContext.allItems.value.size],
        async ([newSearch]) => {
          emit('searchChange', newSearch);
          await nextTick();
          const { filterState, allItems, allGroups } = commandContext;
          const query = String(newSearch).toLocaleLowerCase();
          filterState.filtered.items = new Map(
            [...allItems.value].map(([id, label]) => [id, label.toLocaleLowerCase().includes(query) ? 1 : 0]),
          );
          filterState.filtered.groups = new Set(
            [...allGroups.value]
              .filter(([, ids]) => [...ids].some((id) => filterState.filtered.items.get(id) === 1))
              .map(([id]) => id),
          );
          filterState.filtered.count = [...filterState.filtered.items.values()].filter((score) => score === 1).length;
        },
      );
    }
    return () => h('span', { style: { display: 'none' } });
  },
});

const { t } = useI18n();
const statusLabels = usePipelineStatusLabels();
const router = useRouter();
const apiClient = useApiClient();
const { isOpen, commands, registerCommand, executeCommand, initializeRouter } = useCommandPalette();
const { secretDialog, registryDialog, agentDialog, repositoryDialog, cronDialog } = useGlobalDialogs();
const { storeTheme } = useTheme();

const repos = ref<Repo[]>([]);
const orgs = ref<Org[]>([]);
const searchTerm = ref('');
const loading = ref(false);
const recentPipelines = ref<{ repo: Repo; pipeline: Pipeline }[]>([]);
const { canSee } = usePermissions();
const { isAuthenticated } = useAuthentication();
const pages = computed(() => {
  const labels: Record<string, string> = {
    repos: t('repositories.title'),
    agents: t('admin.settings.agents.agents'),
    autoscalers: t('admin.settings.autoscalers.autoscalers'),
    user: t('user.settings.settings'),
    'user-secrets': t('nav_my_secrets'),
    'user-registries': t('nav_my_registries'),
    'user-crons': t('nav_all_crons'),
    'user-watching': t('nav_all_watches'),
    'user-cli-and-api': t('user.settings.cli_and_api.cli_and_api'),
    'user-access-tokens': t('access_tokens.title'),
    'user-metrics': t('metrics.title'),
    'user-integrations': t('integrations.title'),
    'admin-settings-secrets': t('nav_global_secrets'),
    'admin-settings-registries': t('nav_global_registries'),
    'admin-settings-repos': t('admin.settings.repos.repos'),
    'admin-settings-entities': t('admin.settings.entities.title'),
    'admin-settings-queue': t('admin.settings.queue.queue'),
    'admin-settings-maintenance': t('admin.settings.maintenance.maintenance'),
    'admin-settings-caches': t('caches.admin.title'),
    'admin-settings-notifications': t('admin.settings.notifications.notifications'),
  };
  return Object.entries(labels)
    .filter(
      ([route]) =>
        router.hasRoute(route) &&
        (route === 'repos' || (isAuthenticated && (!route.startsWith('admin-') || canSee(route)))),
    )
    .map(([route, label]) => ({ route, label, icon: NAV_ICONS[route] }));
});
function goToPage(name: string) {
  isOpen.value = false;
  void router.push({ name });
}
function goToPipeline(repo: Repo, pipelineId: number) {
  isOpen.value = false;
  void router.push({ name: 'repo-pipeline', params: { repoId: repo.id, pipelineId } });
}

const MAX_SUGGESTIONS = 3;

// Handle search state changes from the command input
function handleSearchChange(search: string) {
  searchTerm.value = search;
}

// Sort repos by most recent pipeline activity
const sortedRepos = computed(() => {
  return repos.value.toSorted((a, b) => {
    const aTime = a.last_pipeline?.created ?? 0;
    const bTime = b.last_pipeline?.created ?? 0;
    return bTime - aTime; // Most recent first
  });
});

// Show limited items when not searching, all items when searching
const displayedRepos = computed(() => {
  if (searchTerm.value.length > 0) {
    return repos.value;
  }
  const reposToShow = Math.min(sortedRepos.value.length, Math.max(0, MAX_SUGGESTIONS - orgs.value.length));
  return sortedRepos.value.slice(0, reposToShow);
});

const displayedOrgs = computed(() => {
  if (searchTerm.value.length > 0) {
    return orgs.value;
  }
  const remainingSlots = MAX_SUGGESTIONS - displayedRepos.value.length;
  return orgs.value.slice(0, remainingSlots);
});

// Load fresh suggestions each time the palette opens.
watch(isOpen, async (open) => {
  if (!open) return;
  searchTerm.value = '';
  loading.value = true;
  try {
    const [reposData, orgsData] = await Promise.all([
      apiClient.getActiveRepos({ silent: true }),
      isAuthenticated ? apiClient.getUserOrgs({ silent: true }) : Promise.resolve([]),
    ]);
    repos.value = reposData || [];
    orgs.value = orgsData || [];
    recentPipelines.value = repos.value.flatMap((repo) =>
      repo.last_pipeline ? [{ repo, pipeline: repo.last_pipeline }] : [],
    );
    const results = await Promise.allSettled(
      sortedRepos.value.slice(0, 10).map(async (repo) => {
        const pipelines = await apiClient.getPipelineList(repo.id, { perPage: 5 }, { silent: true });
        return (pipelines || []).map((pipeline) => ({ repo, pipeline }));
      }),
    );
    const entries = new Map(recentPipelines.value.map((entry) => [`${entry.repo.id}-${entry.pipeline.number}`, entry]));
    for (const result of results)
      if (result.status === 'fulfilled') {
        for (const entry of result.value) entries.set(`${entry.repo.id}-${entry.pipeline.number}`, entry);
      }
    recentPipelines.value = [...entries.values()].toSorted((a, b) => b.pipeline.created - a.pipeline.created);
  } catch {
    recentPipelines.value = [];
  } finally {
    loading.value = false;
  }
});

function goToRepo(repo: Repo) {
  isOpen.value = false;
  router.push({ name: 'repo', params: { repoId: repo.id } });
}

function goToOrg(org: Org) {
  isOpen.value = false;
  router.push({ name: 'org', params: { orgId: org.id } });
}

// Computed command labels for reactivity
const commandLabels = computed(() => ({
  addSecret: t('secrets.add'),
  addRepository: t('repo.add'),
  addRegistry: t('registries.add'),
  addAgent: t('admin.settings.agents.add'),
  addCron: t('repo.settings.crons.add'),
  toggleTheme: t('command_palette.toggle_theme'),
}));

// Get current theme label for display
const currentThemeLabel = computed(() => {
  switch (storeTheme.value) {
    case 'light':
      return t('user.settings.general.theme.light');
    case 'dark':
      return t('user.settings.general.theme.dark');
    default:
      return t('user.settings.general.theme.auto');
  }
});

// Get icon for current theme
const themeIcon = computed(() => {
  switch (storeTheme.value) {
    case 'light':
      return 'ph:sun';
    case 'dark':
      return 'ph:moon';
    default:
      return 'ph:circle-half';
  }
});

// Toggle theme: light -> dark -> auto -> light
function toggleTheme() {
  if (storeTheme.value === 'light') {
    storeTheme.value = 'dark';
  } else if (storeTheme.value === 'dark') {
    storeTheme.value = 'auto';
  } else {
    storeTheme.value = 'light';
  }
}

// Register all global commands on mount
onMounted(() => {
  // Initialize router for keyboard shortcuts
  initializeRouter(router);

  registerCommand({
    id: 'add-secret',
    get label() {
      return commandLabels.value.addSecret;
    },
    icon: 'plus',
    keywords: ['secret', 'add', 'create'],
    action: () => secretDialog.open(),
  });

  registerCommand({
    id: 'add-repository',
    get label() {
      return commandLabels.value.addRepository;
    },
    icon: 'plus',
    keywords: ['repository', 'repo', 'add', 'activate'],
    action: () => repositoryDialog.open(),
  });

  registerCommand({
    id: 'add-registry',
    get label() {
      return commandLabels.value.addRegistry;
    },
    icon: 'plus',
    keywords: ['registry', 'docker', 'add', 'create'],
    action: () => registryDialog.open(),
  });

  registerCommand({
    id: 'add-agent',
    get label() {
      return commandLabels.value.addAgent;
    },
    icon: 'plus',
    keywords: ['agent', 'add', 'create'],
    action: () => agentDialog.open(),
  });

  registerCommand({
    id: 'add-cron',
    get label() {
      return commandLabels.value.addCron;
    },
    icon: 'plus',
    keywords: ['cron', 'schedule', 'scheduled', 'job', 'add', 'create'],
    action: () => cronDialog.open(),
  });

  registerCommand({
    id: 'toggle-theme',
    get label() {
      return `${commandLabels.value.toggleTheme} (${currentThemeLabel.value})`;
    },
    get icon() {
      return themeIcon.value;
    },
    keywords: ['theme', 'dark', 'light', 'auto', 'system', 'mode', 'toggle', 'appearance'],
    action: toggleTheme,
  });
});
</script>
