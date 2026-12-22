<template>
  <div class="@container/steps flex h-full w-full flex-col gap-1 pb-2 text-foreground">
    <div
      class="mb-1 flex min-h-8 shrink-0 flex-wrap items-center justify-between gap-x-3 gap-y-1 px-1 text-xs text-muted-foreground"
    >
      <!-- The run's author, ref and commit sit under the page title, so this row only holds the panel controls. -->
      <div class="flex shrink-0 items-center space-x-1">
        <slot name="panel-chevron" />
      </div>

      <div class="flex shrink-0 items-center gap-1">
        <!-- Tree/flat view toggle -->
        <TooltipProvider v-if="hasAnyDependencies">
          <Tooltip>
            <TooltipTrigger as-child>
              <button
                class="inline-flex items-center justify-center rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors"
                :aria-label="treeView ? $t('repo.pipeline.actions.flat_view') : $t('repo.pipeline.actions.tree_view')"
                @click="treeView = !treeView"
              >
                <Icon :name="treeView ? 'tasks' : 'list'" size="1rem" />
              </button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              {{ treeView ? $t('repo.pipeline.actions.flat_view') : $t('repo.pipeline.actions.tree_view') }}
            </TooltipContent>
          </Tooltip>
        </TooltipProvider>
      </div>
    </div>
    <Panel v-if="pipeline.workflows === undefined || pipeline.workflows.length === 0">
      <span>{{ $t('repo.pipeline.no_pipeline_steps') }}</span>
    </Panel>
    <div class="relative min-h-0 w-full grow">
      <ScrollArea class="h-full">
        <div class="flex flex-col gap-y-2">
          <template v-for="group in workflowGroups" :key="group.key">
            <!-- Matrix group: multiple workflows sharing same pipeline_name -->
            <PipelineMatrixGroup
              v-if="group.workflows.length > 1"
              :workflows="group.workflows"
              :all-workflows="allWorkflows"
              :group-name="group.key"
              :selected-step-id="selectedStepId"
              :agent-details="agentDetails"
              :is-canceling-workflow="isCancelingWorkflow"
              :is-rerunning-workflow="isRerunningWorkflow"
              :is-rerunning-step="isRerunningStep"
              :tree-view="treeView"
              @update:selected-step-id="selectStep"
              @cancel-workflow="cancelWorkflow($event)"
              @rerun-workflow="rerunWorkflow($event)"
              @rerun-step="(wfId: number, sId: number) => rerunStep(wfId, sId)"
            />
            <!-- Single workflow: render as before -->
            <div v-else class="rounded-md border border-border bg-card p-2">
              <!-- Workflow Labels -->
              <div
                v-if="group.workflows[0].environ && Object.keys(group.workflows[0].environ).length > 0"
                class="flex flex-wrap justify-end gap-x-1 gap-y-2 pr-1 pt-1 text-xs pb-2"
              >
                <div v-for="(value, key) in group.workflows[0].environ" :key="key" class="flex min-w-0 max-w-full">
                  <Badge :label="key" :value="value" />
                </div>
              </div>
              <!-- Workflow Row -->
              <div
                class="group/row flex items-center gap-1 h-8 px-1 transition-colors hover:bg-accent cursor-pointer"
                @click="toggleWorkflow(group.workflows[0].id)"
              >
                <button
                  type="button"
                  class="flex h-full min-w-0 cursor-pointer items-center gap-1 rounded-sm text-left focus-visible:outline-2 focus-visible:outline-ring"
                  data-testid="workflow-toggle"
                  :aria-expanded="!workflowsCollapsed[group.workflows[0].id]"
                >
                  <!-- Chevron -->
                  <Icon
                    name="chevron-right"
                    class="shrink-0 transition-transform duration-150"
                    :class="{ 'rotate-90 transform': !workflowsCollapsed[group.workflows[0].id] }"
                  />
                  <!-- Status Icon -->
                  <PipelineStatusIcon :status="group.workflows[0].state" class="h-4 w-4 shrink-0 mr-0.5" />
                  <!-- Name -->
                  <span class="min-w-0 font-medium truncate" :title="group.workflows[0].name">
                    {{ group.workflows[0].name }}
                  </span>
                </button>
                <!-- Workflow depends_on tooltip -->
                <TooltipProvider v-if="group.workflows[0].depends_on && group.workflows[0].depends_on.length > 0">
                  <Tooltip>
                    <TooltipTrigger as-child>
                      <span class="shrink-0 text-muted-foreground">
                        <Icon name="dependency" size="0.85rem" />
                      </span>
                    </TooltipTrigger>
                    <TooltipContent>
                      {{
                        $t('repo.pipeline.actions.workflow_depends_on_tooltip', {
                          names: group.workflows[0].depends_on.join(', '),
                        })
                      }}
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
                <AttemptSwitcher
                  v-if="workflowHasReruns(group.workflows[0])"
                  :current="group.workflows[0].attempt"
                  :attempts="workflowAttempts(group.workflows[0])"
                  @select="switchAttempt(group.workflows[0], $event)"
                />
                <!-- Spacer -->
                <span class="flex-1" />
                <!-- Agent -->
                <TooltipProvider v-if="group.workflows[0].agent_id">
                  <Tooltip>
                    <TooltipTrigger as-child>
                      <RouterLink
                        :to="agentRoute(group.workflows[0].agent_id)"
                        class="shrink-0 text-muted-foreground hover:text-foreground flex items-center gap-1.5"
                        :aria-label="getAgent(group.workflows[0].agent_id)?.name ?? `#${group.workflows[0].agent_id}`"
                        @click.stop
                      >
                        <Icon name="agent" class="w-4 h-4" />
                        <span class="text-sm hidden @md/steps:inline truncate max-w-[100px]">
                          {{ getAgentDisplay(group.workflows[0].agent_id) }}
                        </span>
                      </RouterLink>
                    </TooltipTrigger>
                    <TooltipContent>
                      <div class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 text-xs">
                        <div class="col-span-2 font-medium mb-1">
                          {{ getAgent(group.workflows[0].agent_id)?.name ?? `#${group.workflows[0].agent_id}` }}
                        </div>
                        <template v-if="getAgent(group.workflows[0].agent_id)">
                          <span class="opacity-70">{{ $t('repo.pipeline.agent_tooltip.platform') }}</span>
                          <span>{{ getAgent(group.workflows[0].agent_id)!.platform }}</span>
                          <span class="opacity-70">{{ $t('repo.pipeline.agent_tooltip.backend') }}</span>
                          <span>{{ getAgent(group.workflows[0].agent_id)!.backend }}</span>
                          <span class="opacity-70">{{ $t('repo.pipeline.agent_tooltip.workflows') }}</span>
                          <span>{{
                            `${getAgent(group.workflows[0].agent_id)!.running_workflows} / ${getAgent(group.workflows[0].agent_id)!.capacity}`
                          }}</span>
                          <template v-if="getAgent(group.workflows[0].agent_id)!.backend === 'docker'">
                            <span class="opacity-70">{{ $t('repo.pipeline.agent_tooltip.limit_mem') }}</span>
                            <span>{{ formatBytes(getAgent(group.workflows[0].agent_id)!.limit_mem, $t) }}</span>
                            <span class="opacity-70">{{ $t('repo.pipeline.agent_tooltip.limit_cpu_quota') }}</span>
                            <span>{{
                              formatCPUQuota(getAgent(group.workflows[0].agent_id)!.limit_cpu_quota, $t)
                            }}</span>
                          </template>
                        </template>
                      </div>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
                <!-- Rerun -->
                <span v-if="hasPushPermission && isWorkflowCompleted(group.workflows[0])" :class="REVEAL_ON_ROW_HOVER">
                  <IconButton
                    :is-loading="isRerunningWorkflow[group.workflows[0].id]"
                    icon="solar:restart-bold"
                    class="shrink-0 text-muted-foreground hover:text-foreground hover:bg-accent"
                    :title="$t('repo.pipeline.actions.rerun_workflow')"
                    @click.stop="rerunWorkflow(group.workflows[0].id)"
                  />
                </span>
                <!-- Cancel -->
                <WorkflowCancelButton
                  v-if="
                    hasPushPermission &&
                    (group.workflows[0].state === 'pending' || group.workflows[0].state === 'running')
                  "
                  :workflow="group.workflows[0].name"
                  :is-loading="isCancelingWorkflow[group.workflows[0].id]"
                  @click.stop="cancelWorkflow(group.workflows[0].id)"
                />
                <!-- Duration -->
                <span class="shrink-0 text-right tabular-nums pr-1">
                  <PipelineStepDuration
                    v-if="group.workflows[0].started !== group.workflows[0].finished"
                    :workflow="group.workflows[0]"
                  />
                </span>
              </div>
              <!-- Canceled Message -->
              <div v-if="group.workflows[0].state === 'killed'" class="flex items-center gap-1 h-8 px-1">
                <span class="shrink-0 w-4" />
                <span class="shrink-0 w-4" />
                <span class="italic text-xs text-destructive">
                  {{ $t('repo.pipeline.actions.canceled_by_user') }}
                </span>
              </div>
              <!-- Workflow error, e.g. a denied CI quota that stopped it before any step ran -->
              <div
                v-else-if="
                  group.workflows[0].error &&
                  (group.workflows[0].state === 'failure' || group.workflows[0].state === 'error')
                "
                class="flex items-start gap-1 px-1 py-1.5"
                data-testid="workflow-error"
              >
                <span class="shrink-0 w-4" />
                <Icon name="alert" class="mt-0.5 size-3.5 shrink-0 text-destructive" />
                <span class="min-w-0 break-words text-xs text-destructive">{{ group.workflows[0].error }}</span>
              </div>
              <!-- Steps -->
              <div v-show="!workflowsCollapsed[group.workflows[0].id]" data-testid="workflow-steps">
                <div
                  v-for="(node, nodeIdx) in getStepNodes(group.workflows[0])"
                  :key="node.step.pid"
                  class="group/row flex items-center gap-1 h-8 px-1 transition-colors hover:bg-accent cursor-pointer border-b border-border last:border-b-0"
                  :class="{
                    'border-t border-border': nodeIdx === 0,
                    'bg-accent shadow-[inset_2px_0_0_var(--primary)]': node.step.pid === selectedStepId,
                  }"
                  @click="selectStep(node.step.pid)"
                >
                  <!-- Base indentation spacer -->
                  <span class="shrink-0 w-4" />
                  <!-- Tree connectors for nested steps -->
                  <template v-if="treeView && node.depth > 0">
                    <span
                      v-for="d in node.depth"
                      :key="d"
                      class="step-tree-connector shrink-0 w-4 h-8 relative"
                      :class="{
                        'connector-vertical': d < node.depth && node.connectorLines[d - 1],
                        'connector-branch': d === node.depth && !node.isLast,
                        'connector-last': d === node.depth && node.isLast,
                      }"
                    />
                  </template>
                  <button
                    type="button"
                    class="flex h-full min-w-0 cursor-pointer items-center gap-1 rounded-sm text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
                    data-testid="step-select"
                    :aria-current="node.step.pid === selectedStepId ? 'step' : undefined"
                  >
                    <PipelineStatusIcon
                      :service="node.step.type === StepType.Service"
                      :status="node.step.state"
                      class="h-4 w-4 shrink-0 mr-0.5"
                    />
                    <span
                      class="min-w-0 truncate"
                      :class="{ 'text-muted-foreground': node.step.state === 'skipped' }"
                      :title="node.step.name"
                      >{{ node.step.name
                      }}<span class="text-muted-foreground">{{
                        stepDupSuffix(group.workflows[0], node.step)
                      }}</span></span
                    >
                  </button>
                  <span v-if="node.step.state === 'preparing'" class="shrink-0 text-xs text-info">
                    {{ $t('repo.pipeline.status.preparing') }}
                  </span>
                  <PipelineStepSkipNote :step="node.step" :workflow="group.workflows[0]" />
                  <PipelineCacheStepMarker v-if="node.step.type === StepType.Cache" />
                  <!-- Multi-dependency tooltip -->
                  <TooltipProvider v-if="node.effectiveDeps.length > 1">
                    <Tooltip>
                      <TooltipTrigger as-child>
                        <span class="shrink-0 text-muted-foreground">
                          <Icon name="dependency" size="0.85rem" />
                        </span>
                      </TooltipTrigger>
                      <TooltipContent>
                        {{
                          $t('repo.pipeline.actions.depends_on_tooltip', {
                            names: node.effectiveDeps.join(', '),
                          })
                        }}
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                  <span class="flex-1" />
                  <!-- Rerun step -->
                  <span v-if="hasPushPermission && isStepCompleted(node.step)" :class="REVEAL_ON_ROW_HOVER">
                    <IconButton
                      :is-loading="isRerunningStep[node.step.id]"
                      icon="solar:restart-bold"
                      class="shrink-0 text-muted-foreground hover:text-foreground hover:bg-accent"
                      size="0.9rem"
                      :title="$t('repo.pipeline.actions.rerun_step')"
                      @click.stop="rerunStep(group.workflows[0].id, node.step.id)"
                    />
                  </span>
                  <span class="shrink-0 text-right tabular-nums pr-1">
                    <PipelineStepDuration :step="node.step" />
                  </span>
                </div>
              </div>
            </div>
          </template>
        </div>
      </ScrollArea>
    </div>
  </div>
</template>

<script lang="ts" setup>
import usePermissions from '~/compositions/usePermissions';
import AttemptSwitcher from '~/components/repo/pipeline/AttemptSwitcher.vue';
import Badge from '~/components/atomic/Badge.vue';
import Icon from '~/components/atomic/Icon.vue';
import IconButton from '~/components/atomic/IconButton.vue';
import Panel from '~/components/layout/Panel.vue';
import PipelineCacheStepMarker from '~/components/repo/pipeline/PipelineCacheStepMarker.vue';
import PipelineMatrixGroup from '~/components/repo/pipeline/PipelineMatrixGroup.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import PipelineStepDuration from '~/components/repo/pipeline/PipelineStepDuration.vue';
import PipelineStepSkipNote from '~/components/repo/pipeline/PipelineStepSkipNote.vue';
import { REVEAL_ON_ROW_HOVER } from '~/components/repo/pipeline/row-reveal';
import { usePipelineReruns } from '~/components/repo/pipeline/usePipelineReruns';
import WorkflowCancelButton from '~/components/repo/pipeline/WorkflowCancelButton.vue';

import { ScrollArea } from '~/components/ui/scroll-area';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';
import useApiClient from '~/compositions/useApiClient';
import { requiredInject } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import { formatBytes, formatCPUQuota } from '~/lib/agent-utils';
import { announce } from '~/lib/announce';
import { StepType } from '~/lib/api/types';
import type { Agent, Pipeline, PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import type { StepTreeNode } from '~/lib/pipeline-utils';
import {
  buildStepTree,
  duplicateStepNameIndexes,
  getDisplayedAttempts,
  getWorkflowAttempts,
  hasReruns,
  identifyMatrixGroups,
  stepForAttemptSwitch,
} from '~/lib/pipeline-utils';
import { usePipelineStore } from '~/store/pipelines';
import { computed, ref, toRef, watch } from 'vue';
import { useI18n } from 'vue-i18n';

const props = defineProps<{
  pipeline: Pipeline;
  selectedStepId?: number | null;
}>();

const emit = defineEmits<{
  (event: 'update:selected-step-id', selectedStepId: number): void;
}>();

const pipeline = toRef(props, 'pipeline');
const selectedStepId = toRef(props, 'selectedStepId');
const repo = requiredInject('repo');
const repoPermissions = requiredInject('repo-permissions');
const { can } = usePermissions();

function agentRoute(agentId?: number) {
  return can('agents:write') && agentId
    ? { name: 'admin-agent-detail', params: { id: agentId } }
    : { name: 'user-agents' };
}
const apiClient = useApiClient();
const notifications = useNotifications();
const pipelineStore = usePipelineStore();
const i18n = useI18n();

const allWorkflows = computed(() => pipeline.value.workflows || []);
// Render the attempt the selected step belongs to, falling back to the latest
// attempt. Pinning this to the latest attempt would make the attempt dropdown a
// no-op for previous runs (#1520).
const workflowGroups = computed(() =>
  identifyMatrixGroups(getDisplayedAttempts(allWorkflows.value, selectedStepId.value)),
);

const treeView = ref(true);

const hasAnyDependencies = computed(() =>
  allWorkflows.value.some(
    (wf) =>
      (wf.depends_on && wf.depends_on.length > 0) || wf.children.some((s) => s.depends_on && s.depends_on.length > 0),
  ),
);

const stepNameDupIndexes = computed(() => {
  const map = new Map<number, Map<number, number>>();
  for (const wf of allWorkflows.value) {
    map.set(wf.id, duplicateStepNameIndexes(wf.children));
  }
  return map;
});

function stepDupSuffix(workflow: PipelineWorkflow, step: PipelineStep): string {
  const index = stepNameDupIndexes.value.get(workflow.id)?.get(step.pid);
  return index ? ` (${index})` : '';
}

function getStepNodes(workflow: PipelineWorkflow): StepTreeNode[] {
  if (treeView.value) {
    return buildStepTree(workflow.children);
  }
  const dagRootNames = new Set(
    workflow.children.filter((s) => !s.depends_on || s.depends_on.length === 0).map((s) => s.name),
  );
  return workflow.children.map((step) => ({
    step,
    depth: 0,
    isLast: true,
    connectorLines: [],
    effectiveDeps: (step.depends_on ?? []).filter((d) => !dagRootNames.has(d)),
  }));
}

const workflowsCollapsed = ref<Record<PipelineStep['id'], boolean>>(
  pipeline.value.workflows && pipeline.value.workflows.length > 1
    ? (pipeline.value.workflows || []).reduce(
        (collapsed, workflow) => ({
          ...collapsed,
          [workflow.id]:
            ['success', 'skipped', 'blocked'].includes(workflow.state) &&
            !workflow.children.some((child) => child.pid === selectedStepId.value),
        }),
        {},
      )
    : {},
);

const isCancelingWorkflow = ref<Record<number, boolean>>({});
const {
  rerunningWorkflows: isRerunningWorkflow,
  rerunningSteps: isRerunningStep,
  rerunWorkflow,
  rerunStep,
} = usePipelineReruns(pipeline);
const agentDetails = ref<Record<number, Agent>>({});

const hasPushPermission = computed(() => repoPermissions.value && repoPermissions.value.push);

function toggleWorkflow(id: number) {
  workflowsCollapsed.value[id] = !workflowsCollapsed.value[id];
}

function getAgentDisplay(agentId: number): string {
  const agent = agentDetails.value[agentId];
  return agent?.name || '';
}

function getAgent(agentId: number): Agent | undefined {
  return agentDetails.value[agentId];
}

async function loadAgentDetails() {
  if (!pipeline.value.workflows) {
    return;
  }

  const agentIds = new Set<number>();

  // Collect all unique agent IDs from workflows
  pipeline.value.workflows.forEach((workflow) => {
    if (workflow.agent_id) {
      agentIds.add(workflow.agent_id);
    }
  });

  // Nothing to load
  if (agentIds.size === 0) {
    return;
  }

  // Load details for each agent
  const details: Record<number, Agent> = {};
  for (const agentId of agentIds) {
    try {
      const agent = await apiClient.getAgent(agentId, { silent: true });
      details[agentId] = agent;
    } catch (error) {
      console.warn(`Failed to load agent ${agentId}:`, error);
    }
  }

  // Update all at once to ensure reactivity
  agentDetails.value = details;
}

// Load agent details when component mounts and when workflows change
watch(
  () => pipeline.value.workflows,
  (workflows) => {
    if (workflows && workflows.length > 0) {
      loadAgentDetails();
    }
  },
  { immediate: true },
);

async function cancelWorkflow(workflowId: number) {
  if (!repo.value || !pipeline.value?.number) return;
  isCancelingWorkflow.value = { ...isCancelingWorkflow.value, [workflowId]: true };
  try {
    await apiClient.cancelWorkflow(repo.value.id, pipeline.value.number, workflowId);
    // Add a small delay to ensure the backend has time to process the cancel request
    await new Promise((resolve) => setTimeout(resolve, 500));
    // Reload the pipeline from the backend to get the real workflow state
    await pipelineStore.loadPipeline(repo.value.id, pipeline.value.number);
    announce(i18n.t('repo.pipeline.actions.notify_text_cancel_success'));
  } catch {
    notifications.notify({
      title: i18n.t('notify_title_error'),
      text: i18n.t('unknown_error'),
      type: 'error',
    });
  } finally {
    isCancelingWorkflow.value = { ...isCancelingWorkflow.value, [workflowId]: false };
  }
}

function workflowAttempts(workflow: PipelineWorkflow) {
  return getWorkflowAttempts(allWorkflows.value, workflow);
}

function workflowHasReruns(workflow: PipelineWorkflow) {
  return hasReruns(allWorkflows.value, workflow);
}

function isWorkflowCompleted(workflow: PipelineWorkflow) {
  return workflow.state !== 'pending' && workflow.state !== 'running';
}

function isStepCompleted(step: PipelineStep) {
  return step.state !== 'pending' && step.state !== 'preparing' && step.state !== 'running';
}

function switchAttempt(workflow: PipelineWorkflow, targetAttempt: PipelineWorkflow) {
  // When switching to a different attempt, expand it and keep looking at the
  // same step where the target attempt ran it too, so switching between runs of
  // the same workflow stays on the step the user was reading.
  workflowsCollapsed.value[targetAttempt.id] = false;
  const selectedName = workflow.children.find((s) => s.pid === selectedStepId.value)?.name;
  const target = stepForAttemptSwitch(targetAttempt, selectedName);
  if (target) {
    selectStep(target.pid);
  }
}

function selectStep(stepId: number) {
  emit('update:selected-step-id', stepId);
}
</script>

<style scoped>
.step-tree-connector {
  --connector-color: var(--color-border);
}

/* Vertical line through the full height (ancestor still has children below) */
.connector-vertical::before {
  content: '';
  position: absolute;
  left: 50%;
  top: 0;
  bottom: 0;
  width: 1px;
  background: var(--connector-color);
}

/* Branch connector: vertical line + horizontal branch (├──) */
.connector-branch::before {
  content: '';
  position: absolute;
  left: 50%;
  top: 0;
  bottom: 0;
  width: 1px;
  background: var(--connector-color);
}
.connector-branch::after {
  content: '';
  position: absolute;
  left: 50%;
  top: 50%;
  width: 50%;
  height: 1px;
  background: var(--connector-color);
}

/* Last child connector: vertical line from top to middle + horizontal branch (└──) */
.connector-last::before {
  content: '';
  position: absolute;
  left: 50%;
  top: 0;
  height: 50%;
  width: 1px;
  background: var(--connector-color);
}
.connector-last::after {
  content: '';
  position: absolute;
  left: 50%;
  top: 50%;
  width: 50%;
  height: 1px;
  background: var(--connector-color);
}
</style>
