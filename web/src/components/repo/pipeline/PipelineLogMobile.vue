<template>
  <div class="flex flex-col min-h-0 overflow-hidden">
    <div
      class="flex flex-col flex-1 min-h-0 relative"
      @touchstart.passive="handleTouchStart"
      @touchend.passive="handleTouchEnd"
    >
      <PipelineLog
        v-model:step-id="selectedStepIdLocal"
        :pipeline="pipeline"
        :previous-step-id="previousStepId"
        :next-step-id="nextStepId"
        :auto-follow-enabled="autoFollowEnabled"
        :hide-timestamps="false"
        class="flex-1 min-h-0"
        @update:auto-follow-enabled="$emit('update:auto-follow-enabled', $event)"
      >
        <template #step-identity>
          <button
            type="button"
            class="flex min-h-10 min-w-0 flex-1 items-center gap-2 rounded-md text-left focus-visible:outline-2 focus-visible:outline-ring pointer-coarse:h-[44px]"
            aria-haspopup="dialog"
            :aria-expanded="bottomSheetOpen"
            data-testid="mobile-step-trigger"
            @click="bottomSheetOpen = true"
          >
            <PipelineStatusIcon :status="currentStep?.state || 'pending'" class="h-5 w-5 shrink-0" />
            <span class="min-w-0 flex-1">
              <span class="block truncate text-sm font-medium text-foreground">{{ currentStep?.name }}</span>
              <span class="block truncate text-xs text-muted-foreground" data-testid="mobile-step-summary">
                <span v-if="failureSummary" class="font-medium text-foreground after:mx-1 after:content-['·']">{{
                  failureSummary
                }}</span>
                {{ currentWorkflow?.name }}
              </span>
            </span>
            <span class="sr-only">{{ $t('repo.pipeline.all_steps') }}</span>
            <Icon name="chevron-down" class="h-4 w-4 shrink-0 text-muted-foreground" />
          </button>
        </template>
        <template #menu-items>
          <DropdownMenuItem
            v-if="hasPushPermission && currentWorkflow && isWorkflowCompleted"
            class="gap-2"
            data-testid="mobile-rerun-workflow"
            :disabled="isRerunningWorkflow[currentWorkflow.id]"
            @select="rerunWorkflow(currentWorkflow!.id)"
          >
            <Icon v-if="isRerunningWorkflow[currentWorkflow.id]" name="spinner" class="h-4 w-4 animate-spin" />
            <Icon v-else name="solar:restart-bold" class="h-4 w-4" />
            {{ $t('repo.pipeline.actions.rerun_workflow') }}
          </DropdownMenuItem>
          <DropdownMenuCheckboxItem
            data-testid="mobile-step-details"
            :model-value="stepInfoExpanded"
            @update:model-value="toggleDetails"
          >
            {{ $t('repo.pipeline.details') }}
          </DropdownMenuCheckboxItem>
        </template>
        <template #header-details>
          <div v-if="stepInfoExpanded" class="order-last basis-full space-y-2 border-t px-1 py-2">
            <div v-if="currentStep?.finished && currentStep.exit_code !== undefined" class="flex items-center gap-2">
              <span class="text-sm text-muted-foreground">{{ $t('repo.pipeline.exit_code_label') }}</span>
              <span
                class="text-sm border rounded-full px-2 py-0.5"
                :class="
                  currentStep.exit_code === 0
                    ? 'border-green-500 text-green-700 dark:text-green-400'
                    : 'border-destructive text-destructive'
                "
              >
                {{ currentStep.exit_code }}
              </span>
            </div>
            <div v-if="agentDisplay" class="flex items-center gap-2">
              <span class="text-sm text-muted-foreground">{{ $t('repo.pipeline.agent_label') }}</span>
              <RouterLink
                :to="agentRoute(currentWorkflow?.agent_id)"
                class="text-sm text-primary hover:text-primary/80"
              >
                {{ agentDisplay }}
              </RouterLink>
            </div>
            <div v-if="currentStep?.started" class="flex items-center gap-2">
              <span class="text-sm text-muted-foreground">{{ $t('repo.pipeline.duration_label') }}</span>
              <PipelineStepDuration :step="currentStep" class="text-sm" />
            </div>
          </div>
        </template>
      </PipelineLog>
    </div>

    <!-- Bottom Sheet: Step Navigation -->
    <Sheet v-model:open="bottomSheetOpen">
      <SheetContent side="bottom" class="h-[70dvh] flex flex-col p-4 pt-2">
        <SheetHeader class="pb-2">
          <SheetTitle>{{ $t('repo.pipeline.steps_sheet_title') }}</SheetTitle>
          <SheetDescription>{{ $t('repo.pipeline.select_step') }}</SheetDescription>
        </SheetHeader>
        <div class="flex-1 min-h-0 overflow-hidden">
          <ScrollArea class="h-full">
            <div class="flex flex-col gap-y-2 pb-4">
              <div
                v-for="workflow in displayedWorkflows"
                :key="workflow.id"
                class="rounded-md border border-border bg-card p-2"
              >
                <!-- Workflow Header with Chevron -->
                <div class="flex items-center gap-2 mb-2 w-full">
                  <button
                    class="flex items-center gap-2 flex-1 min-w-0 min-h-8 text-left hover:opacity-80 transition-opacity"
                    :aria-expanded="!workflowsCollapsed[workflow.id]"
                    @click="toggleWorkflow(workflow.id)"
                  >
                    <Icon
                      name="chevron-right"
                      class="size-4 transition-transform duration-200 text-muted-foreground shrink-0"
                      :class="{ 'rotate-90': !workflowsCollapsed[workflow.id] }"
                    />
                    <PipelineStatusIcon :status="workflow.state" class="h-4 w-4 shrink-0" />
                    <span class="font-medium text-foreground truncate">{{ workflow.name }}</span>
                  </button>
                  <AttemptSwitcher
                    v-if="sheetWorkflowHasReruns(workflow)"
                    :current="workflow.attempt"
                    :attempts="sheetWorkflowAttempts(workflow)"
                    @select="sheetSwitchAttempt(workflow, $event)"
                  />
                  <IconButton
                    v-if="hasPushPermission && isSheetWorkflowCompleted(workflow)"
                    :is-loading="isRerunningWorkflow[workflow.id]"
                    icon="solar:restart-bold"
                    class="shrink-0 text-primary hover:text-primary/80 hover:bg-accent"
                    :title="$t('repo.pipeline.actions.rerun_workflow')"
                    @click="rerunWorkflow(workflow.id)"
                  />
                </div>
                <!-- Steps -->
                <div v-show="!workflowsCollapsed[workflow.id]" class="space-y-1">
                  <div
                    v-for="step in workflow.children"
                    :key="step.pid"
                    role="button"
                    tabindex="0"
                    class="flex items-center gap-3 p-2 rounded transition-colors hover:bg-accent cursor-pointer ml-4"
                    :class="{ 'bg-accent': step.pid === stepId }"
                    :aria-current="step.pid === stepId ? 'step' : undefined"
                    @click="handleStepSelect(step.pid)"
                    @keydown.enter.self="handleStepSelect(step.pid)"
                    @keydown.space.self.prevent="handleStepSelect(step.pid)"
                  >
                    <PipelineStatusIcon :service="step.type === 'service'" :status="step.state" class="h-4 w-4" />
                    <span class="flex-1 inline-flex items-center gap-1 min-w-0 text-sm text-foreground">
                      <span class="truncate">{{ step.name }}</span>
                      <PipelineCacheStepMarker v-if="step.type === 'cache'" />
                    </span>
                    <PipelineStepSkipNote :step="step" :workflow="workflow" />
                    <PipelineStepDuration :step="step" class="text-xs text-muted-foreground" />
                  </div>
                </div>
              </div>
            </div>
          </ScrollArea>
        </div>
      </SheetContent>
    </Sheet>
  </div>
</template>

<script lang="ts" setup>
import usePermissions from '~/compositions/usePermissions';
import AttemptSwitcher from '~/components/repo/pipeline/AttemptSwitcher.vue';
import { computed, ref, toRef, watch, onMounted } from 'vue';
import { useI18n } from 'vue-i18n';
import { useStorage } from '@vueuse/core';

import PipelineCacheStepMarker from './PipelineCacheStepMarker.vue';
import PipelineLog from './PipelineLog.vue';
import PipelineStatusIcon from './PipelineStatusIcon.vue';
import PipelineStepDuration from './PipelineStepDuration.vue';
import PipelineStepSkipNote from './PipelineStepSkipNote.vue';
import { usePipelineReruns } from './usePipelineReruns';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '~/components/ui/sheet';
import { DropdownMenuCheckboxItem, DropdownMenuItem } from '~/components/ui/dropdown-menu';
import { ScrollArea } from '~/components/ui/scroll-area';
import Icon from '~/components/atomic/Icon.vue';
import IconButton from '~/components/atomic/IconButton.vue';
import { requiredInject } from '~/compositions/useInjectProvide';
import useApiClient from '~/compositions/useApiClient';
import type { Pipeline, PipelineWorkflow } from '~/lib/api/types';
import { getDisplayedAttempts, getWorkflowAttempts, hasReruns, stepForAttemptSwitch } from '~/lib/pipeline-utils';
import { isFailingStep } from '~/lib/step-skip-reason';

const props = withDefaults(
  defineProps<{
    pipeline: Pipeline;
    stepId: number;
    previousStepId?: number | null;
    nextStepId?: number | null;
    autoFollowEnabled?: boolean;
  }>(),
  {
    autoFollowEnabled: false,
  },
);

const emit = defineEmits<{
  (event: 'update:step-id', stepId: number | null): void;
  (event: 'update:auto-follow-enabled', value: boolean): void;
}>();

const apiClient = useApiClient();
const repoPermissions = requiredInject('repo-permissions');
const { can } = usePermissions();

function agentRoute(agentId?: number) {
  return can('agents:write') && agentId
    ? { name: 'admin-agent-detail', params: { id: agentId } }
    : { name: 'user-agents' };
}
const hasPushPermission = computed(() => repoPermissions.value && repoPermissions.value.push);
const { rerunningWorkflows: isRerunningWorkflow, rerunWorkflow } = usePipelineReruns(toRef(props, 'pipeline'));
const { t } = useI18n();

// Persistent state
const stepInfoExpanded = useStorage('crow:mobile-step-info-expanded', false);

// Transient state
const bottomSheetOpen = ref(false);
const touchStartX = ref(0);
const touchStartY = ref(0);
const workflowsCollapsed = ref<Record<number, boolean>>({});
const agentDetails = ref<{ name?: string } | null>(null);

// Computed properties
const selectedStepIdLocal = computed({
  get: () => props.stepId,
  set: (val) => emit('update:step-id', val),
});

const allWorkflows = computed(() => props.pipeline?.workflows || []);
// Show the attempt the selected step belongs to, latest attempt otherwise, so
// the sheet follows the run the log pane is showing (#1520).
const displayedWorkflows = computed(() => getDisplayedAttempts(allWorkflows.value, props.stepId));

const currentStep = computed(() => {
  if (!props.stepId) return null;

  // Search all workflows (not just latest) so older attempts' steps are found
  for (const workflow of allWorkflows.value) {
    const step = workflow.children?.find((s) => s.pid === props.stepId);
    if (step) return step;
  }
  return null;
});

const currentWorkflow = computed(() => {
  if (!props.stepId) return null;

  // Search all workflows (not just latest) so older attempts' steps are found
  for (const workflow of allWorkflows.value) {
    const step = workflow.children?.find((s) => s.pid === props.stepId);
    if (step) return workflow;
  }
  return null;
});

// The first thing to know about a failed step, and the reason the log is open.
const failureSummary = computed(() => {
  const step = currentStep.value;
  if (!step || !isFailingStep(step)) return '';
  return step.exit_code ? t('repo.pipeline.failed_with_code', { exitCode: step.exit_code }) : t('repo.pipeline.failed');
});

const agentDisplay = computed(() => {
  const agentId = currentWorkflow.value?.agent_id;
  if (!agentId) return '';

  const agentName = agentDetails.value?.name;
  if (agentName) {
    return agentName;
  }
  return agentId.toString();
});

// Methods
function navigateStep(stepId: number | null) {
  if (stepId !== null) {
    emit('update:step-id', stepId);
  }
}

function toggleDetails() {
  stepInfoExpanded.value = !stepInfoExpanded.value;
}

function handleStepSelect(stepId: number) {
  emit('update:step-id', stepId);
  bottomSheetOpen.value = false;
}

function toggleWorkflow(workflowId: number) {
  workflowsCollapsed.value[workflowId] = !workflowsCollapsed.value[workflowId];
}

function handleTouchStart(event: TouchEvent) {
  touchStartX.value = event.touches[0].clientX;
  touchStartY.value = event.touches[0].clientY;
}

function handleTouchEnd(event: TouchEvent) {
  const touchEndX = event.changedTouches[0].clientX;
  const touchEndY = event.changedTouches[0].clientY;

  const deltaX = touchEndX - touchStartX.value;
  const deltaY = touchEndY - touchStartY.value;

  const minSwipeDistance = 50;

  // Check if it's a horizontal swipe (more horizontal than vertical)
  if (Math.abs(deltaX) > Math.abs(deltaY) && Math.abs(deltaX) > minSwipeDistance) {
    if (deltaX > 0 && props.previousStepId) {
      navigateStep(props.previousStepId);
    } else if (deltaX < 0 && props.nextStepId) {
      navigateStep(props.nextStepId);
    }
  }
}

// Load agent details when workflow changes
async function loadAgentDetails() {
  const agentId = currentWorkflow.value?.agent_id;
  if (!agentId) {
    agentDetails.value = null;
    return;
  }

  try {
    agentDetails.value = await apiClient.getAgent(agentId, { silent: true });
  } catch (error) {
    console.warn(`Failed to load agent ${agentId}:`, error);
    agentDetails.value = null;
  }
}

const isWorkflowCompleted = computed(() => {
  const wf = currentWorkflow.value;
  return wf != null && wf.state !== 'pending' && wf.state !== 'running';
});

function sheetWorkflowAttempts(workflow: PipelineWorkflow) {
  return getWorkflowAttempts(allWorkflows.value, workflow);
}

function sheetWorkflowHasReruns(workflow: PipelineWorkflow) {
  return hasReruns(allWorkflows.value, workflow);
}

function isSheetWorkflowCompleted(workflow: PipelineWorkflow) {
  return workflow.state !== 'pending' && workflow.state !== 'running';
}

function sheetSwitchAttempt(_workflow: PipelineWorkflow, targetAttempt: PipelineWorkflow) {
  workflowsCollapsed.value[targetAttempt.id] = false;
  const target = stepForAttemptSwitch(targetAttempt, currentStep.value?.name);
  if (target) {
    handleStepSelect(target.pid);
  }
}

// Watch for workflow changes
watch(currentWorkflow, async () => {
  await loadAgentDetails();
});

onMounted(async () => {
  await loadAgentDetails();
});
</script>
