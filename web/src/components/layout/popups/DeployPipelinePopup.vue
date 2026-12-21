<template>
  <Dialog :open="open" @update:open="(val) => !val && $emit('close')">
    <DialogContent class="sm:max-w-2xl max-h-[85vh] overflow-y-auto">
      <DialogHeader class="text-left">
        <DialogTitle>{{ $t('repo.deploy_pipeline.title', { pipelineId: pipelineNumber }) }}</DialogTitle>
      </DialogHeader>

      <ErrorState
        v-if="loadError !== undefined && options === undefined"
        compact
        :error="loadError"
        :title="$t('repo.deploy_pipeline.load_failed')"
        :retrying="isLoadingTarget"
        @retry="loadOptions"
      />

      <div
        v-else-if="options === undefined"
        class="flex items-center gap-2 py-8 justify-center text-sm text-muted-foreground"
      >
        <Spinner />
        {{ $t('repo.deploy_pipeline.loading') }}
      </div>

      <form v-else class="space-y-6" @submit.prevent="triggerDeployPipeline">
        <fieldset class="space-y-2">
          <legend class="text-sm font-medium">{{ $t('repo.deploy_pipeline.environment.title') }}</legend>
          <p class="text-sm text-muted-foreground">
            <i18n-t v-if="options.environments.length > 0" keypath="repo.deploy_pipeline.environment.desc" tag="span">
              <code>{{ environmentFilter }}</code>
            </i18n-t>
            <i18n-t v-else keypath="repo.deploy_pipeline.environment.none_declared" tag="span">
              <code>{{ environmentFilter }}</code>
            </i18n-t>
          </p>
          <div class="flex flex-wrap gap-2" role="radiogroup">
            <Button
              v-for="env in options.environments"
              :key="env"
              type="button"
              size="sm"
              role="radio"
              :aria-checked="!customEnvironment && environment === env"
              :variant="!customEnvironment && environment === env ? 'default' : 'outline'"
              @click="selectEnvironment(env)"
            >
              {{ env }}
            </Button>
            <Button
              v-if="allowCustomEnvironment && options.environments.length > 0"
              type="button"
              size="sm"
              role="radio"
              :aria-checked="customEnvironment"
              :variant="customEnvironment ? 'default' : 'outline'"
              @click="customEnvironment = true"
            >
              {{ $t('repo.deploy_pipeline.environment.custom') }}
            </Button>
          </div>
          <Input
            v-if="customEnvironment"
            v-model="customEnvironmentValue"
            :aria-label="$t('repo.deploy_pipeline.environment.custom_placeholder')"
            :placeholder="$t('repo.deploy_pipeline.environment.custom_placeholder')"
          />
          <p v-if="customEnvironment && environmentPatterns.length > 0" class="text-xs text-muted-foreground">
            {{ $t('repo.deploy_pipeline.environment.patterns', { patterns: environmentPatterns.join(', ') }) }}
          </p>
        </fieldset>

        <fieldset v-if="targetEnvironment !== ''" class="space-y-2">
          <legend class="text-sm font-medium">{{ $t('repo.deploy_pipeline.task.title') }}</legend>
          <p class="text-sm text-muted-foreground">
            <i18n-t keypath="repo.deploy_pipeline.task.desc" tag="span">
              <code>{{ taskFilter }}</code>
            </i18n-t>
          </p>
          <div class="flex flex-wrap gap-2" role="radiogroup">
            <Button
              type="button"
              size="sm"
              role="radio"
              :aria-checked="!customTask && task === ''"
              :variant="!customTask && task === '' ? 'default' : 'outline'"
              @click="selectTask('')"
            >
              {{ $t('repo.deploy_pipeline.task.none') }}
            </Button>
            <Button
              v-for="t in options.tasks"
              :key="t"
              type="button"
              size="sm"
              role="radio"
              :aria-checked="!customTask && task === t"
              :variant="!customTask && task === t ? 'default' : 'outline'"
              @click="selectTask(t)"
            >
              {{ t }}
            </Button>
            <Button
              type="button"
              size="sm"
              role="radio"
              :aria-checked="customTask"
              :variant="customTask ? 'default' : 'outline'"
              @click="customTask = true"
            >
              {{ $t('repo.deploy_pipeline.task.custom') }}
            </Button>
          </div>
          <Input
            v-if="customTask"
            v-model="customTaskValue"
            :aria-label="$t('repo.deploy_pipeline.task.custom_placeholder')"
            :placeholder="$t('repo.deploy_pipeline.task.custom_placeholder')"
          />
        </fieldset>

        <section v-if="targetEnvironment !== ''" class="space-y-2" aria-live="polite">
          <div class="flex items-center gap-2 text-sm font-medium">
            {{ $t('repo.deploy_pipeline.workflows.title') }}
            <Spinner v-if="isLoadingTarget" />
          </div>
          <p v-if="!isLoadingTarget && options.workflows.length === 0" class="text-sm text-destructive">
            {{ $t('repo.deploy_pipeline.workflows.empty') }}
          </p>
          <ul v-else class="space-y-2">
            <li v-for="wf in options.workflows" :key="wf.name" class="flex flex-wrap items-center gap-x-2 gap-y-1">
              <Badge variant="secondary">{{ wf.name }}</Badge>
              <span
                v-if="wf.approval"
                class="flex items-center gap-1 text-sm text-muted-foreground"
                data-testid="deploy-approval"
              >
                <PhSealCheck class="size-4 shrink-0" aria-hidden="true" />
                {{ approvalText(wf.approval) }}
              </span>
            </li>
          </ul>
        </section>

        <ManualVariablesPanel
          v-if="targetEnvironment !== '' && grouped.all.length > 0"
          v-model="variableValues"
          :grouped="grouped"
          :has-selection="true"
        />

        <InputField v-slot="{ id }" :label="$t('repo.deploy_pipeline.variables.title')">
          <span class="mb-2 text-sm text-muted-foreground">{{ $t('repo.deploy_pipeline.variables.desc') }}</span>
          <KeyValueEditor
            :id="id"
            v-model="additionalVariables"
            :key-placeholder="$t('repo.deploy_pipeline.variables.name')"
            :value-placeholder="$t('repo.deploy_pipeline.variables.value')"
            :delete-title="$t('repo.deploy_pipeline.variables.delete')"
            @update:is-valid="isAdditionalVariablesValid = $event"
          />
        </InputField>

        <DialogFooter class="sm:justify-start">
          <Button type="submit" :disabled="!isFormValid || isSubmitting">
            <Spinner v-if="isSubmitting" />
            {{ $t('repo.deploy_pipeline.trigger') }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { PhSealCheck } from '@phosphor-icons/vue';
import { computed, ref, toRef, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import InputField from '~/components/form/InputField.vue';
import KeyValueEditor from '~/components/form/KeyValueEditor.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import ManualVariablesPanel from '~/components/layout/popups/ManualVariablesPanel.vue';
import {
  getSelectedWorkflowDefault,
  groupManualVariables,
  mismatchedPattern,
} from '~/components/layout/popups/manualVariableGroups';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog';
import { Input } from '~/components/ui/input';
import { Spinner } from '~/components/ui/spinner';
import useApiClient from '~/compositions/useApiClient';
import { requiredInject } from '~/compositions/useInjectProvide';
import { useLoadingOverlay } from '~/compositions/useLoadingOverlay';
import type { DeployApproval, DeployOptions, ManualWorkflow } from '~/lib/api/types';

const props = defineProps<{
  open: boolean;
  pipelineNumber: string;
}>();

const emit = defineEmits<{
  (event: 'close'): void;
}>();

const apiClient = useApiClient();
const overlay = useLoadingOverlay();
const i18n = useI18n();
const repo = requiredInject('repo');
const router = useRouter();
const pipelineNumber = toRef(props, 'pipelineNumber');

// Environments are the same for every target, so the first response keeps them.
const options = ref<DeployOptions>();
const isLoadingTarget = ref(false);
const loadError = ref<unknown>();

const environment = ref('');
const customEnvironment = ref(false);
const customEnvironmentValue = ref('');
const task = ref('');
const customTask = ref(false);
const customTaskValue = ref('');

const variableValues = ref<Record<string, string>>({});
const additionalVariables = ref<Record<string, string>>({});
const isAdditionalVariablesValid = ref(true);
const isSubmitting = ref(false);

const environmentPatterns = computed(() => options.value?.environment_patterns ?? []);
const allowCustomEnvironment = computed(
  () =>
    options.value !== undefined &&
    (options.value.any_environment || environmentPatterns.value.length > 0 || options.value.environments.length === 0),
);

const targetEnvironment = computed(() =>
  (customEnvironment.value ? customEnvironmentValue.value : environment.value).trim(),
);
const targetTask = computed(() => (customTask.value ? customTaskValue.value : task.value).trim());

function selectEnvironment(env: string) {
  customEnvironment.value = false;
  environment.value = env;
}

function selectTask(t: string) {
  customTask.value = false;
  task.value = t;
}

let requestId = 0;
async function loadOptions() {
  const id = ++requestId;
  const target = { environment: targetEnvironment.value, task: targetTask.value };
  isLoadingTarget.value = true;
  loadError.value = undefined;
  try {
    // The first load reports its error in place; later ones through the API client.
    const result = await apiClient.getPipelineDeployOptions(repo.value.id, pipelineNumber.value, target, {
      silent: options.value === undefined,
    });
    if (id !== requestId) return;
    const first = options.value === undefined;
    options.value = first ? result : { ...result, environments: options.value!.environments };
    if (first) {
      if (result.environments.length === 0) {
        customEnvironment.value = true;
      } else if (result.environments.length === 1 && !allowCustomEnvironment.value) {
        environment.value = result.environments[0];
      }
    }
  } catch (error) {
    if (id === requestId) loadError.value = error;
  } finally {
    if (id === requestId) isLoadingTarget.value = false;
  }
}

let debounce: ReturnType<typeof setTimeout> | undefined;
watch(
  () => props.open,
  (open) => {
    if (open && options.value === undefined) void loadOptions();
  },
  { immediate: true },
);
watch([targetEnvironment, targetTask], () => {
  if (options.value === undefined || targetEnvironment.value === '') return;
  isLoadingTarget.value = true;
  clearTimeout(debounce);
  // Typed targets wait for a pause; clicked ones load at once.
  const delay = customEnvironment.value || customTask.value ? 300 : 0;
  debounce = setTimeout(() => void loadOptions(), delay);
});

// A task only some workflows of the old target knew is dropped with it.
watch(
  () => options.value?.tasks,
  (tasks) => {
    if (!customTask.value && task.value !== '' && !(tasks ?? []).includes(task.value)) task.value = '';
  },
);

// YAML keys, shown as code inside translated text.
const environmentFilter = 'when.environment';
const taskFilter = 'when.task';

function approvalText(approval: DeployApproval): string {
  const approvers = [
    ...(approval.users ?? []),
    ...(approval.teams ?? []).map((team) => i18n.t('repo.deploy_pipeline.approval.team', { team })),
  ];
  const text =
    approvers.length > 0
      ? i18n.t('repo.deploy_pipeline.approval.by', { approvers: approvers.join(', ') })
      : i18n.t('repo.deploy_pipeline.approval.anyone');
  return approval.timeout
    ? `${text} ${i18n.t('repo.deploy_pipeline.approval.timeout', { timeout: approval.timeout })}`
    : text;
}

const workflows = computed<ManualWorkflow[]>(() =>
  (options.value?.workflows ?? []).map((wf) => ({
    name: wf.name,
    pipeline_name: wf.name,
    has_manual: false,
    variables: wf.variables,
  })),
);
const grouped = computed(() => groupManualVariables(workflows.value, new Set(workflows.value.map((wf) => wf.name))));

watch(
  () => grouped.value.all,
  (vars) => {
    const next = { ...variableValues.value };
    for (const v of vars) next[v.name] ??= getSelectedWorkflowDefault(v);
    variableValues.value = next;
  },
);

const areVariablesValid = computed(() =>
  grouped.value.all.every((v) => {
    const value = variableValues.value[v.name] ?? '';
    return (!v.required || value !== '') && mismatchedPattern(v, value) === undefined;
  }),
);

const isFormValid = computed(
  () =>
    targetEnvironment.value !== '' &&
    !isLoadingTarget.value &&
    (options.value?.workflows.length ?? 0) > 0 &&
    areVariablesValid.value &&
    isAdditionalVariablesValid.value,
);

function variablePayload(): Record<string, string> {
  const result = { ...additionalVariables.value };
  for (const v of grouped.value.all) {
    const value = variableValues.value[v.name] ?? '';
    if (value === '' && !v.required) continue;
    result[v.name] = value;
  }
  return result;
}

async function triggerDeployPipeline() {
  isSubmitting.value = true;
  try {
    const newPipeline = await overlay.withOverlay(i18n.t('loading_overlay.deploying_pipeline'), () =>
      apiClient.deployPipeline(repo.value.id, pipelineNumber.value, {
        id: '',
        environment: targetEnvironment.value,
        task: targetTask.value,
        variables: variablePayload(),
      }),
    );

    emit('close');

    await router.push({
      name: 'repo-pipeline',
      params: {
        pipelineId: newPipeline.number,
      },
    });
  } catch {
    // The API client shows the server's error. Keep the dialog open so the
    // entered target, task and variables are not lost.
  } finally {
    isSubmitting.value = false;
  }
}
</script>
