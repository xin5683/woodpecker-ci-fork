<template>
  <Dialog :open="open" @update:open="(val) => !val && !isSubmitting && $emit('close')">
    <!-- No `min-w` here: `w-full` already fills up to `sm:max-w-4xl`, while a min
         width would push the dialog past the viewport between 640px and 784px. -->
    <DialogContent class="sm:max-w-4xl max-h-[85vh] overflow-y-auto" @open-auto-focus="onOpenAutoFocus">
      <DialogHeader class="text-left">
        <DialogTitle>{{ $t('repo.manual_pipeline.title') }}</DialogTitle>
        <DialogDescription>
          {{ $t('repo.manual_pipeline.desc') }}
        </DialogDescription>
      </DialogHeader>

      <!-- Branch/tag selector below header -->
      <div class="flex items-center gap-2 text-sm pb-2 border-b">
        <Popover v-model:open="refPickerOpen">
          <PopoverTrigger as-child>
            <Button
              ref="refTrigger"
              variant="outline"
              role="combobox"
              :aria-expanded="refPickerOpen"
              :disabled="loading"
              class="h-8 w-auto min-w-40 justify-between"
            >
              <span class="flex min-w-0 items-center gap-1.5">
                <Icon
                  v-if="selectedRef"
                  :name="selectedRef.type === 'tag' ? 'tag' : 'branch'"
                  class="h-3.5 w-3.5 shrink-0 opacity-70"
                />
                <span class="truncate">{{ selectedRef?.name || $t('repo.manual_pipeline.select_ref') }}</span>
              </span>
              <Icon name="ph:arrows-down-up" class="ml-2 h-4 w-4 shrink-0 opacity-50" />
            </Button>
          </PopoverTrigger>
          <PopoverContent
            class="w-auto min-w-[var(--reka-popover-trigger-width)] max-w-[min(24rem,90vw)] p-0"
            align="start"
          >
            <Command>
              <CommandInput v-model="refSearch" :placeholder="$t('repo.manual_pipeline.select_ref')" />
              <CommandList>
                <CommandEmpty>{{ $t('no_search_results') }}</CommandEmpty>
                <CommandGroup :heading="$t('repo.manual_pipeline.branches')">
                  <CommandItem
                    v-for="branch in branches"
                    :key="`branch:${branch}`"
                    :value="branch"
                    :title="branch"
                    class="cursor-pointer"
                    @select="selectRef('branch', branch)"
                  >
                    <Icon
                      name="ph:check"
                      class="mr-2 h-4 w-4"
                      :class="isSelected('branch', branch) ? 'opacity-100' : 'opacity-0'"
                    />
                    <span class="truncate">{{ branch }}</span>
                    <span v-if="branch === repo.default_branch" class="ml-1 shrink-0 text-muted-foreground">{{
                      $t('repo.manual_pipeline.default_branch_suffix')
                    }}</span>
                  </CommandItem>
                </CommandGroup>
                <!-- Omitted entirely when the forge cannot list tags, so the
                     picker degrades to branches only instead of erroring. -->
                <CommandGroup v-if="tags.length > 0" :heading="$t('repo.manual_pipeline.tags')">
                  <CommandItem
                    v-for="tag in tags"
                    :key="`tag:${tag}`"
                    :value="tag"
                    :title="tag"
                    class="cursor-pointer"
                    @select="selectRef('tag', tag)"
                  >
                    <Icon
                      name="ph:check"
                      class="mr-2 h-4 w-4"
                      :class="isSelected('tag', tag) ? 'opacity-100' : 'opacity-0'"
                    />
                    <span class="truncate">{{ tag }}</span>
                  </CommandItem>
                </CommandGroup>
              </CommandList>
            </Command>
          </PopoverContent>
        </Popover>
      </div>

      <ErrorState
        v-if="refsError"
        compact
        :error="refsError"
        :title="$t('repo.manual_pipeline.fetch_branches_failed')"
        :retrying="loading"
        @retry="fetchRefs"
      />

      <div v-else-if="loading" class="flex justify-center items-center py-8">
        <Icon name="spinner" class="h-6 w-6 animate-spin" />
      </div>

      <p
        v-else-if="!selectedRef"
        class="py-6 text-center text-sm text-muted-foreground"
        data-testid="manual-pipeline-select-ref"
      >
        {{ $t('repo.manual_pipeline.select_ref_hint') }}
      </p>

      <ErrorState
        v-else-if="workflowsError"
        compact
        :error="workflowsError"
        :title="$t('repo.manual_pipeline.fetch_workflows_failed')"
        @retry="loadWorkflows"
      />

      <form v-else class="space-y-4" @submit.prevent="triggerManualPipeline">
        <!-- Fixed body height so the dialog doesn't resize when a workflow with many
             variables is selected; each column scrolls internally instead. -->
        <div class="flex flex-col sm:flex-row gap-4 sm:gap-6" :class="{ 'sm:h-[min(60vh,30rem)]': hasWorkflowChoice }">
          <!-- Left: workflow selection -->
          <div
            :class="hasWorkflowChoice ? 'sm:w-2/5 sm:border-r sm:pr-4 sm:overflow-y-auto' : 'w-full'"
            data-testid="manual-pipeline-workflows"
          >
            <div
              v-if="workflowsLoading"
              class="flex flex-col items-center justify-center gap-3 px-4 py-8 text-center"
              role="status"
              aria-live="polite"
            >
              <Icon name="spinner" class="h-5 w-5 animate-spin text-muted-foreground" />
              <div class="space-y-1">
                <p class="text-sm font-medium">{{ $t('repo.manual_pipeline.parsing_workflows') }}</p>
                <p v-if="showExtendedWorkflowLoading" class="text-xs text-muted-foreground">
                  {{ workflowProgressText }}
                </p>
              </div>
              <Progress
                v-if="showExtendedWorkflowLoading && hasWorkflowProgressTotal"
                :model-value="workflowProgressPercent"
                class="h-1.5 max-w-48"
              />
            </div>
            <WorkflowSelector
              v-else
              :workflows="workflows"
              :selected-workflows="selectedWorkflows"
              :warnings="workflowWarnings"
              @update:selected-workflows="selectedWorkflows = $event"
              @quick-start="handleQuickStart"
            />
          </div>

          <!-- Right: variables (top divider on mobile where columns stack) -->
          <div v-if="hasWorkflowChoice" class="flex-1 min-w-0 border-t pt-4 sm:border-t-0 sm:pt-0 sm:overflow-y-auto">
            <ManualVariablesPanel
              v-model="variableValues"
              :grouped="grouped"
              :has-selection="selectedWorkflows.size > 0"
            />
          </div>
        </div>

        <FormErrorAlert :error="runFailure">
          <a
            v-if="stepsFilteredOut"
            href="https://docs.crowci.com/dev/usage/workflow-syntax/#when-1"
            target="_blank"
            rel="noopener noreferrer"
            class="text-primary underline"
          >
            {{ $t('repo.manual_pipeline.when_condition_help') }}
          </a>
        </FormErrorAlert>

        <DialogFooter>
          <Button type="submit" :disabled="!isFormValid || isSubmitting">
            <Icon v-if="isSubmitting" name="spinner" class="mr-1 h-4 w-4 animate-spin" />
            <Icon v-else name="play" class="mr-1 h-4 w-4" />
            {{ $t('repo.manual_pipeline.trigger') }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import WorkflowSelector from '~/components/form/WorkflowSelector.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import FormErrorAlert from '~/components/layout/FormErrorAlert.vue';
import {
  getSelectedWorkflowDefault,
  groupManualVariables,
  mismatchedPattern,
} from '~/components/layout/popups/manualVariableGroups';
import ManualVariablesPanel from '~/components/layout/popups/ManualVariablesPanel.vue';
import { Button } from '~/components/ui/button';
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '~/components/ui/command';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '~/components/ui/dialog';
import { Popover, PopoverContent, PopoverTrigger } from '~/components/ui/popover';
import { Progress } from '~/components/ui/progress';
import useApiClient from '~/compositions/useApiClient';
import { requiredInject } from '~/compositions/useInjectProvide';
import { usePaginate } from '~/compositions/usePaginate';
import { PipelineFilteredError } from '~/lib/api/client';
import type { ManualVariable, ManualWorkflow, ManualWorkflowsProgress, Pipeline } from '~/lib/api/types';
import { computed, nextTick, onScopeDispose, ref, useTemplateRef, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

const props = defineProps<{
  open: boolean;
}>();

const emit = defineEmits<{
  (event: 'close'): void;
}>();

const apiClient = useApiClient();
const i18n = useI18n();
const router = useRouter();

const repo = requiredInject('repo');

type RefKind = 'branch' | 'tag';
// A branch and a tag may share a name, so the kind has to be tracked alongside it.
interface SelectedRef {
  type: RefKind;
  name: string;
}

const branches = ref<string[]>([]);
const tags = ref<string[]>([]);
const refPickerOpen = ref(false);
const refSearch = ref('');
const selectedRef = ref<SelectedRef | null>(null);

const workflows = ref<ManualWorkflow[]>([]);
const selectedWorkflows = ref<Set<string>>(new Set());
const workflowWarnings = ref<string[]>([]);
const workflowsLoading = ref(false);
const workflowLoadingSeconds = ref(0);
const showExtendedWorkflowLoading = computed(() => workflowLoadingSeconds.value >= 3);
const workflowProgress = ref<ManualWorkflowsProgress>({ stage: 'fetching', current: 0, total: 0 });
const hasWorkflowProgressTotal = computed(() => Number(workflowProgress.value.total ?? 0) > 0);
const workflowProgressPercent = computed(() => {
  if (!workflowProgress.value.total) return 0;
  return (Number(workflowProgress.value.current ?? 0) / workflowProgress.value.total) * 100;
});
const workflowProgressText = computed(() => {
  const progress = workflowProgress.value;
  if (progress.stage === 'parsing' && progress.total) {
    return i18n.t('repo.manual_pipeline.parsing_workflows_progress', {
      current: progress.current ?? 0,
      total: progress.total,
    });
  }
  if (progress.stage === 'preprocessing') {
    return i18n.t('repo.manual_pipeline.preprocessing_workflows');
  }
  return i18n.t('repo.manual_pipeline.fetching_workflows');
});
let workflowLoadingIntervalId: ReturnType<typeof setInterval> | null = null;

const loading = ref(false);
const isSubmitting = ref(false);
const runError = ref<unknown>();
// A run with nothing to do is the server's answer to these inputs, not a failed request.
const stepsFilteredOut = computed(() => runError.value instanceof PipelineFilteredError);
const runFailure = computed(() =>
  stepsFilteredOut.value ? new Error(i18n.t('repo.manual_pipeline.steps_filtered_out')) : runError.value,
);
const hasFetchedRefs = ref(false);
const refsError = ref<unknown>();
const workflowsError = ref<unknown>();
const hasWorkflowChoice = computed(() => workflowsLoading.value || workflows.value.length > 0);

const refTrigger = useTemplateRef<{ $el: HTMLElement }>('refTrigger');
let dialogContent: HTMLElement | null = null;

// The picker is disabled while its options load, so focus waits on the dialog until then.
function onOpenAutoFocus(event: Event) {
  event.preventDefault();
  dialogContent = event.target as HTMLElement;
  if (loading.value) {
    dialogContent.focus();
  } else {
    refTrigger.value?.$el.focus();
  }
}

watch(loading, async (isLoading) => {
  if (isLoading || !dialogContent) return;
  await nextTick();
  if (document.activeElement === dialogContent) refTrigger.value?.$el.focus();
});

watch(workflowsLoading, (isLoading) => {
  if (workflowLoadingIntervalId !== null) {
    clearInterval(workflowLoadingIntervalId);
    workflowLoadingIntervalId = null;
  }

  workflowLoadingSeconds.value = 0;
  if (isLoading) {
    workflowLoadingIntervalId = setInterval(() => {
      workflowLoadingSeconds.value += 1;
    }, 1000);
  }
});

onScopeDispose(() => {
  if (workflowLoadingIntervalId !== null) {
    clearInterval(workflowLoadingIntervalId);
  }
});

// Variables derived from the selected workflows
const variableValues = ref<Record<string, string>>({});

const grouped = computed(() => groupManualVariables(workflows.value, selectedWorkflows.value));

const requiredVariablesValid = computed(() =>
  grouped.value.all.every((v) => !v.required || (variableValues.value[v.name] ?? '') !== ''),
);

const variablePatternsValid = computed(() =>
  grouped.value.all.every((v) => mismatchedPattern(v, variableValues.value[v.name] ?? '') === undefined),
);

const isFormValid = computed(() => {
  return (
    selectedRef.value !== null &&
    selectedWorkflows.value.size > 0 &&
    requiredVariablesValid.value &&
    variablePatternsValid.value
  );
});

// The request carries either a branch or a tag, never both: the server rejects
// an ambiguous pair with a 400.
const refPayload = computed(() =>
  selectedRef.value?.type === 'tag' ? { tag: selectedRef.value.name } : { branch: selectedRef.value?.name ?? '' },
);

function isSelected(type: RefKind, name: string): boolean {
  return selectedRef.value?.type === type && selectedRef.value.name === name;
}

function selectRef(type: RefKind, name: string): void {
  selectedRef.value = { type, name };
  refPickerOpen.value = false;
}

watch(refPickerOpen, (isOpen) => {
  if (!isOpen) refSearch.value = '';
});

// Seed defaults when the selection changes, preserving values the user already entered.
watch(grouped, (g) => {
  const next: Record<string, string> = {};
  for (const v of g.all) {
    next[v.name] = variableValues.value[v.name] ?? getSelectedWorkflowDefault(v);
  }
  variableValues.value = next;
});

// Tags are optional per forge: a forge without tag support answers 501, and
// repos simply may not have any. Neither is an error, so failures leave the
// list empty and the picker shows branches only.
async function fetchTags(): Promise<string[]> {
  try {
    return await usePaginate((page) => apiClient.getRepoTags(repo.value.id, { page }));
  } catch (error) {
    console.warn('Tags unavailable for this repo:', error);
    return [];
  }
}

async function fetchRefs() {
  loading.value = true;
  try {
    const [data, tagData] = await Promise.all([
      usePaginate((page) => apiClient.getRepoBranches(repo.value.id, { page }, { silent: true })),
      fetchTags(),
    ]);
    // Sort branches: default branch first, then alphabetically
    const defaultBranch = repo.value.default_branch;
    branches.value = data.sort((a, b) => {
      if (a === defaultBranch) return -1;
      if (b === defaultBranch) return 1;
      return a.localeCompare(b);
    });
    tags.value = tagData;
    // Start on the default branch
    const initialBranch = defaultBranch || data[0] || '';
    selectedRef.value = initialBranch ? { type: 'branch', name: initialBranch } : null;
    hasFetchedRefs.value = true;
    refsError.value = undefined;
  } catch (error) {
    console.error('Failed to fetch branches:', error);
    refsError.value = error;
  } finally {
    loading.value = false;
  }
}

watch([selectedRef, selectedWorkflows], () => {
  runError.value = undefined;
});

// Fetch branches and tags when dialog opens
watch(
  () => props.open,
  (isOpen) => {
    runError.value = undefined;
    if (isOpen && !hasFetchedRefs.value) {
      void fetchRefs();
    }
  },
  { immediate: true },
);

async function loadWorkflows() {
  workflowsError.value = undefined;
  workflowsLoading.value = true;
  workflowProgress.value = { stage: 'fetching', current: 0, total: 0 };
  try {
    const response = await apiClient.getRepoManualWorkflowsWithProgress(repo.value.id, refPayload.value, (progress) => {
      workflowProgress.value = progress;
    });
    workflows.value = response.workflows;
    workflowWarnings.value = response.warnings || [];
    // Reset selection when workflows change
    selectedWorkflows.value = new Set();
  } catch (error) {
    console.error('Failed to fetch workflows:', error);
    workflows.value = [];
    workflowWarnings.value = [];
    workflowsError.value = error;
  } finally {
    workflowsLoading.value = false;
  }
}

// Fetch workflows when the selected ref changes
watch(
  selectedRef,
  (target) => {
    if (!target) {
      workflows.value = [];
      workflowWarnings.value = [];
      selectedWorkflows.value = new Set();
      workflowsError.value = undefined;
      return;
    }

    void loadWorkflows();
  },
  { immediate: true },
);

function buildPayloadFromVariables(vars: ManualVariable[]): Record<string, string> {
  const result: Record<string, string> = {};
  for (const v of vars) {
    // Fall back to the selected-workflow default so quick-start works even
    // when the workflow was never seeded into variableValues.
    const value = variableValues.value[v.name] ?? getSelectedWorkflowDefault(v);
    if (value === '' && !v.required && !v.default) continue;
    result[v.name] = value;
  }
  return result;
}

function buildVariablePayload(): Record<string, string> {
  return buildPayloadFromVariables(grouped.value.all);
}

async function startPipeline(variables: Record<string, string>, workflowNames: string[]) {
  isSubmitting.value = true;
  runError.value = undefined;

  let pipeline: Pipeline;
  try {
    pipeline = await apiClient.createPipeline(
      repo.value.id,
      { ...refPayload.value, variables, workflows: workflowNames },
      { silent: true },
    );
  } catch (error: unknown) {
    console.error('Failed to trigger pipeline:', error);
    runError.value = error;
    return;
  } finally {
    isSubmitting.value = false;
  }

  emit('close');

  selectedWorkflows.value = new Set();
  variableValues.value = {};

  await router.push({
    name: 'repo-pipeline',
    params: {
      pipelineId: pipeline.number,
    },
  });
}

async function triggerManualPipeline() {
  if (selectedWorkflows.value.size === 0 || isSubmitting.value) {
    return;
  }

  await startPipeline(buildVariablePayload(), [...selectedWorkflows.value]);
}

async function handleQuickStart(workflowName: string) {
  if (isSubmitting.value) {
    return;
  }

  const workflow = workflows.value.find((w) => w.name === workflowName);
  await startPipeline(buildPayloadFromVariables(workflow?.variables ?? []), [workflowName]);
}
</script>
