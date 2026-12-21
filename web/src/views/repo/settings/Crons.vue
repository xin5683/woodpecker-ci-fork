<template>
  <Settings
    :title="$t('repo.settings.crons.crons')"
    :description="$t('repo.settings.crons.desc')"
    docs-url="usage/cron"
  >
    <template #headerActions>
      <Button v-if="selectedCron" variant="outline" :disabled="isSaving" @click="selectedCron = undefined">
        <Icon name="back" class="mr-2 h-4 w-4" />
        {{ $t('repo.settings.crons.show') }}
      </Button>
      <Button v-else @click="selectedCron = {}">
        <Icon name="plus" class="mr-2 h-4 w-4" />
        {{ $t('repo.settings.crons.add') }}
      </Button>
    </template>

    <!-- Tabs for List/Calendar view (only show when not editing) -->
    <Tabs v-if="!selectedCron" v-model="activeTab" class="w-full max-w-full overflow-hidden">
      <TabsList segmented class="mb-4 hidden w-fit sm:inline-flex">
        <TabsTrigger segmented value="list">
          <Icon name="list" class="mr-2 h-4 w-4" />
          {{ $t('repo.settings.crons.list_view') }}
        </TabsTrigger>
        <TabsTrigger segmented value="calendar">
          <Icon name="calendar" class="mr-2 h-4 w-4" />
          {{ $t('repo.settings.crons.calendar_view') }}
        </TabsTrigger>
      </TabsList>

      <!-- List View -->
      <TabsContent value="list" class="block">
        <PageState
          :loading="loading"
          :error="error"
          :empty="!crons?.length"
          :error-title="$t('repo.settings.crons.load_failed')"
          @retry="resetPage"
        >
          <template #empty>
            <EmptyState icon="ph:clock" :title="$t('repo.settings.crons.none')">
              <Button size="sm" @click="selectedCron = {}">{{ $t('repo.settings.crons.add') }}</Button>
            </EmptyState>
          </template>
          <div class="rounded-md border">
            <Table ref="tableRef" stacked class="table-fixed">
              <TableHeader>
                <TableRow>
                  <TableHead class="w-56 min-w-40" sortable :sorted="sortedBy('name')" @sort="toggleSort('name')">{{
                    $t('repo.settings.crons.name.name')
                  }}</TableHead>
                  <TableHead
                    class="w-52 min-w-40"
                    sortable
                    :sorted="sortedBy('schedule')"
                    @sort="toggleSort('schedule')"
                    >{{ $t('repo.settings.crons.schedule.title') }}</TableHead
                  >
                  <TableHead class="w-28 min-w-20" sortable :sorted="sortedBy('branch')" @sort="toggleSort('branch')">{{
                    $t('repo.settings.crons.branch.title')
                  }}</TableHead>
                  <TableHead
                    class="w-40 min-w-32"
                    sortable
                    :sorted="sortedBy('next_exec')"
                    @sort="toggleSort('next_exec')"
                    >{{ $t('repo.settings.crons.next_exec') }}</TableHead
                  >
                  <TableHead class="w-28 min-w-24">{{ $t('repo.settings.crons.recent_runs') }}</TableHead>
                  <TableHead class="w-28 min-w-24"
                    ><span class="sr-only">{{ $t('actions') }}</span></TableHead
                  >
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow
                  v-for="cron in sortedRows"
                  :key="cron.id"
                  class="cursor-pointer hover:bg-muted/50"
                  @click="selectedCron = cron"
                >
                  <TableCell
                    class="font-medium overflow-visible"
                    :title="cron.name"
                    :data-stacked="stackedCellRole('name', 'name')"
                  >
                    <div class="flex items-center gap-1">
                      <TooltipProvider v-if="cron.disabled || cron.fail_count > 0">
                        <Tooltip>
                          <TooltipTrigger as-child>
                            <Icon
                              :name="cron.disabled ? 'ph:x-circle' : 'ph:warning'"
                              class="size-4 shrink-0"
                              :class="cron.disabled ? 'text-destructive' : 'text-warning'"
                            />
                          </TooltipTrigger>
                          <TooltipContent side="right" class="max-w-xs">
                            <p v-if="cron.disabled">
                              {{ $t('repo.settings.crons.disabled_tooltip', { count: cron.fail_count }) }}
                            </p>
                            <p v-else>
                              {{
                                $t('repo.settings.crons.failing_tooltip', {
                                  count: cron.fail_count,
                                })
                              }}
                            </p>
                            <p v-if="cron.fail_msg" class="mt-1 text-xs text-muted-foreground font-mono break-all">
                              {{ cron.fail_msg }}
                            </p>
                          </TooltipContent>
                        </Tooltip>
                      </TooltipProvider>
                      <span class="truncate min-w-0">{{ cron.name }}</span>
                      <TooltipProvider>
                        <Tooltip>
                          <TooltipTrigger as-child>
                            <Button
                              variant="ghost"
                              size="icon-sm"
                              class="row-action size-[24px] shrink-0"
                              :aria-label="$t('copy')"
                              @click.stop="copy(cron.name, `name-${cron.id}`)"
                            >
                              <Icon :name="isCopied(`name-${cron.id}`) ? 'ph:check' : 'ph:copy'" class="h-3 w-3" />
                            </Button>
                          </TooltipTrigger>
                          <TooltipContent>
                            <p>{{ isCopied(`name-${cron.id}`) ? $t('copied') : $t('copy') }}</p>
                          </TooltipContent>
                        </Tooltip>
                      </TooltipProvider>
                    </div>
                  </TableCell>
                  <TableCell :data-stacked="stackedCellRole('schedule', 'name')">
                    <CronSchedule :schedule="cron.schedule" />
                  </TableCell>
                  <TableCell
                    :title="cron.branch || repo.default_branch || $t('repo.settings.crons.branch.default')"
                    :data-stacked="stackedCellRole('branch', 'name')"
                  >
                    <span class="text-sm">{{
                      cron.branch || repo.default_branch || $t('repo.settings.crons.branch.default')
                    }}</span>
                  </TableCell>
                  <TableCell
                    :data-stacked="stackedCellRole('next_exec', 'name')"
                    :title="
                      cron.next_exec && cron.next_exec > 0
                        ? date.toLocaleString(new Date(cron.next_exec * 1000))
                        : undefined
                    "
                  >
                    <span v-if="cron.next_exec && cron.next_exec > 0" class="text-sm font-mono">
                      {{ date.toLocaleString(new Date(cron.next_exec * 1000)) }}
                    </span>
                    <span v-else class="text-muted-foreground text-sm">
                      {{ $t('repo.settings.crons.not_executed_yet') }}
                    </span>
                  </TableCell>
                  <TableCell class="overflow-hidden" :data-stacked="stackedCellRole('runs', 'name')" @click.stop>
                    <div
                      v-if="cronRecentRuns[cron.id]?.length"
                      class="flex items-center gap-1 max-w-full overflow-hidden"
                    >
                      <RouterLink
                        v-for="pipeline in cronRecentRuns[cron.id].slice(0, 5)"
                        :key="pipeline.id"
                        :to="{ name: 'repo-pipeline', params: { repoId: repo.id, pipelineId: pipeline.number } }"
                        class="hover:scale-125 transition-all hover:drop-shadow-md rounded-full p-0.5 hover:bg-accent"
                      >
                        <PipelineStatusIcon
                          :status="pipeline.status"
                          :title="`#${pipeline.number} - ${date.toLocaleString(new Date(pipeline.created * 1000))}`"
                          class="size-4"
                        />
                      </RouterLink>
                    </div>
                    <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                    <span v-else class="text-muted-foreground text-sm" aria-hidden="true">—</span>
                  </TableCell>
                  <TableCell
                    class="text-right overflow-visible"
                    :data-stacked="stackedCellRole('actions', 'name')"
                    @click.stop
                  >
                    <RowActions
                      :name="cron.name"
                      :inline="{
                        label: $t('repo.settings.crons.run'),
                        icon: 'play-outline',
                        onSelect: () => runCron(cron),
                      }"
                      :actions="[
                        { label: $t('repo.settings.crons.edit'), icon: 'edit', onSelect: () => (selectedCron = cron) },
                        {
                          label: $t('repo.settings.crons.delete'),
                          icon: 'trash',
                          destructive: true,
                          disabled: isDeleting,
                          onSelect: () => handleDeleteCron(cron),
                        },
                      ]"
                      :loading="isDeleting"
                    />
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
        </PageState>
      </TabsContent>

      <!-- Calendar View -->
      <TabsContent value="calendar">
        <CronsCalendar
          :crons="crons || []"
          @cron-click="handleCronClick"
          @create-cron="handleCreateCronFromDate"
          @edit-cron="handleEditCron"
          @delete-cron="handleDeleteCron"
        />
      </TabsContent>
    </Tabs>

    <!-- Edit/Create Form (shown when selectedCron is set) -->
    <div v-else class="space-y-6">
      <form @submit.prevent="createCron">
        <div class="space-y-4">
          <div class="grid gap-2">
            <Label for="cron-name">{{ $t('repo.settings.crons.name.name') }}</Label>
            <Input
              id="cron-name"
              v-model="selectedCron.name"
              :placeholder="$t('repo.settings.crons.name.placeholder')"
              required
            />
          </div>

          <div class="grid gap-2">
            <Label for="cron-branch">{{ $t('repo.settings.crons.branch.title') }}</Label>
            <Input
              id="cron-branch"
              v-model="selectedCron.branch"
              :placeholder="$t('repo.settings.crons.branch.placeholder')"
            />
          </div>

          <div class="grid gap-2">
            <div class="flex items-center gap-2">
              <Label for="cron-schedule">{{ $t('repo.settings.crons.schedule.title') }}</Label>
              <a
                href="https://pkg.go.dev/github.com/gdgvda/cron#hdr-CRON_Expression_Format"
                target="_blank"
                rel="noopener noreferrer"
                class="text-xs text-muted-foreground hover:text-foreground"
              >
                <Icon name="ph:arrow-square-out" class="h-3 w-3" />
              </a>
            </div>
            <Input
              id="cron-schedule"
              v-model="selectedCron.schedule"
              :placeholder="$t('repo.settings.crons.schedule.placeholder')"
              required
            />
            <CronScheduleHint :schedule="selectedCron.schedule" />
            <p class="text-xs text-muted-foreground">
              {{ $t('repo.settings.crons.timezone_note') }}
            </p>
          </div>

          <FormErrorAlert :error="saveError" />

          <div v-if="isEditingCron" class="text-sm">
            <span v-if="selectedCron.next_exec && selectedCron.next_exec > 0">
              {{ $t('repo.settings.crons.next_exec') }}
              <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
              <span>: {{ date.toLocaleString(new Date(selectedCron.next_exec * 1000)) }}</span>
            </span>
            <span v-else>{{ $t('repo.settings.crons.not_executed_yet') }}</span>
          </div>

          <div class="flex gap-2">
            <Button type="button" variant="outline" :disabled="isSaving" @click="selectedCron = undefined">
              {{ $t('cancel') }}
            </Button>
            <Button type="submit" :disabled="isSaving">
              <Icon v-if="isSaving" name="spinner" class="mr-2 h-4 w-4 animate-spin" />
              {{ isEditingCron ? $t('repo.settings.crons.save') : $t('repo.settings.crons.add') }}
            </Button>
          </div>
        </div>
      </form>
    </div>

    <!-- Quick Create Dialog -->
    <Dialog :open="quickCreateDialogOpen" @update:open="(open) => !isQuickCreating && (quickCreateDialogOpen = open)">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{{ $t('repo.settings.crons.add') }}</DialogTitle>
          <DialogDescription>
            {{ $t('repo.settings.crons.desc') }}
          </DialogDescription>
        </DialogHeader>
        <form class="space-y-4" @submit.prevent="createQuickCron">
          <div class="space-y-2">
            <Label for="quick-cron-name">{{ $t('repo.settings.crons.name.name') }}</Label>
            <Input
              id="quick-cron-name"
              v-model="quickCreateForm.name"
              :placeholder="$t('repo.settings.crons.name.placeholder')"
              required
            />
          </div>
          <div class="space-y-2">
            <Label for="quick-cron-schedule">{{ $t('repo.settings.crons.schedule.title') }}</Label>
            <Input
              id="quick-cron-schedule"
              v-model="quickCreateForm.schedule"
              :placeholder="$t('repo.settings.crons.schedule.placeholder')"
              required
            />
            <CronScheduleHint :schedule="quickCreateForm.schedule" />
            <p class="text-xs text-muted-foreground">{{ $t('repo.settings.crons.timezone_note') }}</p>
          </div>
          <div class="space-y-2">
            <Label for="quick-cron-branch">{{ $t('repo.settings.crons.branch.title') }}</Label>
            <Input
              id="quick-cron-branch"
              v-model="quickCreateForm.branch"
              :placeholder="$t('repo.settings.crons.branch.placeholder')"
            />
          </div>
          <FormErrorAlert :error="quickCreateError" />
          <DialogFooter>
            <Button type="button" variant="outline" :disabled="isQuickCreating" @click="quickCreateDialogOpen = false">
              {{ $t('cancel') }}
            </Button>
            <Button type="submit" :disabled="isQuickCreating">
              {{ $t('repo.settings.crons.save') }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <!-- Shared Delete Confirmation Dialog (for context menu deletes) -->
    <AlertDialog v-if="cronToDelete" v-model:open="sharedDeleteDialogOpen">
      <AlertDialogContent class="bg-background text-foreground">
        <AlertDialogHeader>
          <AlertDialogTitle class="text-foreground">{{ $t('repo.settings.crons.delete') }}</AlertDialogTitle>
          <AlertDialogDescription class="text-muted-foreground">
            {{ $t('repo.settings.crons.delete_confirm', { name: cronToDelete.name }) }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" :action="() => cronToDelete && deleteCronAction(cronToDelete)">
            {{ $t('repo.settings.crons.delete') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </Settings>
</template>

<script lang="ts" setup>
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import FormErrorAlert from '~/components/layout/FormErrorAlert.vue';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import Icon from '~/components/atomic/Icon.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import PageState from '~/components/layout/PageState.vue';
import RowActions from '~/components/layout/RowActions.vue';
import Settings from '~/components/layout/Settings.vue';
import CronSchedule from '~/components/repo/cron/CronSchedule.vue';
import CronScheduleHint from '~/components/repo/cron/CronScheduleHint.vue';
import CronsCalendar from '~/components/repo/cron/CronsCalendar.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';
import { Button } from '~/components/ui/button';
import { Input } from '~/components/ui/input';
import { Label } from '~/components/ui/label';
import {
  stackedCellRole,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  useTableSort,
} from '~/components/ui/table';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '~/components/ui/tabs';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '~/components/ui/dialog';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useDate } from '~/compositions/useDate';
import { requiredInject } from '~/compositions/useInjectProvide';
import { useLoadingOverlay } from '~/compositions/useLoadingOverlay';
import useNotifications from '~/compositions/useNotifications';
import { usePagination } from '~/compositions/usePaginate';
import { useResizableColumns } from '~/compositions/useResizableColumns';
import { announce } from '~/lib/announce';
import type { Cron, Pipeline } from '~/lib/api/types';
import router from '~/router';

const apiClient = useApiClient();
const notifications = useNotifications();
const overlay = useLoadingOverlay();
const i18n = useI18n();
const route = useRoute();
const routerInstance = useRouter();

const repo = requiredInject('repo');
const selectedCron = ref<Partial<Cron>>();

const { isActive: isCopied, copy } = useActionFeedback();
const isEditingCron = computed(() => !!selectedCron.value?.id);
const date = useDate();
const activeTab = ref('list');
const sharedDeleteDialogOpen = ref(false);
const cronToDelete = ref<Cron | null>(null);
const cronRecentRuns = ref<Record<number, Pipeline[]>>({});
const tableRef = ref<InstanceType<typeof Table> | null>(null);

// Resizable columns
const { init: initResizableColumns } = useResizableColumns(
  computed(() => (tableRef.value?.$el as HTMLElement) || null),
);

// Initialize activeTab from URL hash
onMounted(() => {
  const hash = route.hash.replace('#', '');
  if (hash === 'list' || hash === 'calendar') {
    activeTab.value = hash;
  }
});

// Update URL hash when activeTab changes
watch(activeTab, (newTab) => {
  routerInstance.replace({ hash: `#${newTab}` });
});

async function loadCrons(page: number): Promise<Cron[] | null> {
  return apiClient.getCronList(repo.value.id, { page });
}

const { resetPage, data: crons, loading, error } = usePagination(loadCrons, () => !selectedCron.value);

const { sortedRows, sortedBy, toggleSort } = useTableSort(crons, {
  name: (cron) => cron.name,
  schedule: (cron) => cron.schedule,
  branch: (cron) => cron.branch || repo.value.default_branch,
  next_exec: (cron) => cron.next_exec,
});

const {
  doSubmit: createCron,
  isLoading: isSaving,
  error: saveError,
} = useAsyncAction(async () => {
  if (!selectedCron.value) {
    throw new Error("Unexpected: Can't get cron");
  }

  if (isEditingCron.value) {
    await apiClient.updateCron(repo.value.id, selectedCron.value, { silent: true });
  } else {
    await apiClient.createCron(repo.value.id, selectedCron.value, { silent: true });
  }
  if (isEditingCron.value) {
    notifications.notify({ title: i18n.t('repo.settings.crons.notify_text_saved'), type: 'success' });
  } else {
    announce(i18n.t('repo.settings.crons.notify_text_created'));
  }
  selectedCron.value = undefined;
  await resetPage();
});

watch(selectedCron, () => {
  saveError.value = undefined;
});

const { doSubmit: deleteCronAction, isLoading: isDeleting } = useAsyncAction(async (_cron: Cron) => {
  await apiClient.deleteCron(repo.value.id, _cron.id);
  announce(i18n.t('repo.settings.crons.notify_text_deleted'));
  await resetPage();
});

const { doSubmit: runCron } = useAsyncAction(async (_cron: Cron) => {
  const pipeline = await overlay.withOverlay(i18n.t('loading_overlay.triggering_cron'), () =>
    apiClient.runCron(repo.value.id, _cron.id),
  );

  // If we got a valid pipeline, navigate to it
  if (pipeline && typeof pipeline === 'object' && 'number' in pipeline) {
    await router.push({
      name: 'repo-pipeline',
      params: {
        repoId: repo.value.id.toString(),
        pipelineId: pipeline.number.toString(),
      },
    });
  } else {
    // Show success notification if navigation isn't possible
    notifications.notify({ title: i18n.t('repo.settings.crons.run_success'), type: 'success' });
  }
});

function handleCronClick(cron: Cron) {
  selectedCron.value = cron;
}

function handleEditCron(cron: Cron) {
  selectedCron.value = cron;
  activeTab.value = 'list'; // Switch to list view to show the edit form
}

function handleDeleteCron(cron: Cron) {
  // Open the shared delete dialog for this cron
  cronToDelete.value = cron;
  sharedDeleteDialogOpen.value = true;
}

const quickCreateDialogOpen = ref(false);
const quickCreateForm = reactive({
  name: '',
  schedule: '@daily',
  branch: '',
});

function handleCreateCronFromDate() {
  // Reset form and open quick create dialog
  quickCreateForm.name = '';
  quickCreateForm.schedule = '@daily';
  quickCreateForm.branch = '';
  quickCreateDialogOpen.value = true;
}

const {
  doSubmit: createQuickCron,
  isLoading: isQuickCreating,
  error: quickCreateError,
} = useAsyncAction(async () => {
  const cron: Partial<Cron> = {
    name: quickCreateForm.name,
    schedule: quickCreateForm.schedule,
    branch: quickCreateForm.branch,
  };

  const newCron = await apiClient.createCron(repo.value.id, cron as Cron, { silent: true });
  crons.value = [...(crons.value || []), newCron];

  announce(i18n.t('repo.settings.crons.notify_text_created'));

  quickCreateDialogOpen.value = false;
});

watch(quickCreateDialogOpen, () => {
  quickCreateError.value = undefined;
});

async function fetchAllRecentRuns() {
  try {
    if (!crons.value || crons.value.length === 0) {
      return;
    }

    // Fetch ALL pipelines (like calendar view does)
    const allPipelines = await apiClient.getPipelineList(repo.value.id, {
      page: 1,
      perPage: 50,
    });

    if (!allPipelines || allPipelines.length === 0) {
      return;
    }

    // Filter to only cron events
    const cronPipelines = allPipelines.filter((p) => p.event === 'cron');

    if (cronPipelines.length === 0) {
      return;
    }

    // Group pipelines by cron name (message field - same as calendar view)
    const pipelinesByCronName: Record<string, Pipeline[]> = {};
    for (const pipeline of cronPipelines) {
      const cronName = pipeline.message || ''; // Use message field like calendar view does
      if (!pipelinesByCronName[cronName]) {
        pipelinesByCronName[cronName] = [];
      }
      pipelinesByCronName[cronName].push(pipeline);
    }

    // Assign pipelines to each cron
    cronRecentRuns.value = {};
    for (const cron of crons.value) {
      const matchingPipelines = pipelinesByCronName[cron.name] || [];
      if (matchingPipelines.length > 0) {
        cronRecentRuns.value[cron.id] = matchingPipelines.slice(0, 5);
      }
    }
  } catch (error) {
    console.error('Failed to fetch recent runs for crons:', error);
  }
}

// Watch for crons changes and fetch recent runs
watch(
  crons,
  async (newCrons) => {
    if (newCrons && newCrons.length > 0) {
      await fetchAllRecentRuns();
      // Initialize resizable columns after table renders
      await nextTick();
      initResizableColumns();
    }
  },
  { immediate: true, deep: true },
);

useCrowTitle(computed(() => [i18n.t('repo.settings.crons.crons'), repo.value.full_name]));
</script>
