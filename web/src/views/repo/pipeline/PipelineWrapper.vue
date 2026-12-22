<!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
<template>
  <NotFound
    v-if="notFound"
    :title="$t('not_found.pipeline_title', { pipelineId })"
    :description="$t('not_found.pipeline_description', { repo: repo.full_name })"
    :back-to="repoListRoute"
    :back-label="$t('not_found.back_pipelines')"
  />
  <!--
    `errors` is absent only from the abbreviated pipelines of the activity feed, which
    also lack changed files. Waiting for the full record means the tabs mount together
    in the declared order instead of the count tabs registering late and landing last.
    The key resets the tabs and the landing step when moving to another pipeline.
  -->
  <Scaffold
    v-else-if="pipeline && repo && pipeline.errors !== undefined && (!loadError || hasFullRecord)"
    :key="pipelineId"
    enable-tabs
    :fluid-content="route.name === 'repo-pipeline' || route.name === 'repo-pipeline-graph'"
    full-width-header
    :class="{ '[&>header]:hidden': isPhone }"
  >
    <template #breadcrumb>
      <PageBreadcrumb
        :items="[
          { label: repo.owner, to: { name: 'org', params: { orgId: repo.org_id } } },
          { label: repo.name, to: repoListRoute },
          { label: $t('repo.pipeline.pipeline', { pipelineId }) },
        ]"
      >
        <!-- Shares the breadcrumb's row, so the tab bar and actions stay put across tabs. -->
        <router-link
          v-if="failedStep && !isOnFailingLog"
          :to="{ name: 'repo-pipeline', params: { stepId: failedStep.pid } }"
          class="group ml-2 flex min-w-0 shrink-1000 items-baseline gap-2"
          data-testid="pipeline-failure-summary"
          aria-current="false"
          :title="failureTitle || undefined"
        >
          <span class="min-w-0 truncate font-medium text-status-failure group-hover:underline">{{
            failedStep.exit_code
              ? $t('repo.pipeline.step_failed_with_code', { step: failedStep.name, exitCode: failedStep.exit_code })
              : $t('repo.pipeline.step_failed', { step: failedStep.name })
          }}</span>
          <span
            v-if="failureText"
            class="min-w-0 flex-1 truncate font-mono group-hover:text-foreground"
            data-testid="pipeline-failure-line"
            >{{ failureText }}</span
          >
        </router-link>
      </PageBreadcrumb>
    </template>
    <template #title>
      <span class="min-w-0 truncate" :title="message" data-testid="pipeline-title"
        ><template v-for="(segment, i) in titleSegments" :key="i"
          ><a
            v-if="segment.href"
            :href="segment.href"
            target="_blank"
            rel="noopener noreferrer"
            class="text-link hover:underline"
            >{{ segment.text }}</a
          ><template v-else>{{ segment.text }}</template></template
        ></span
      >
    </template>
    <template #subtitle>
      <span
        class="inline-flex items-center rounded-md border px-1.5 text-xs leading-5 font-medium"
        :class="pipelineStatusBadgeClass(pipeline.status)"
        data-testid="pipeline-status-badge"
        >{{ statusLabels[pipeline.status] }}</span
      >
      <span data-testid="pipeline-event">{{ eventLabel(pipeline.event) }}</span>
      <a
        v-if="pullRequestHref"
        class="inline-flex min-w-0 items-center gap-1.5 hover:text-foreground hover:underline"
        :href="pullRequestHref"
        target="_blank"
        rel="noopener noreferrer"
        :title="refTitle"
        data-testid="pipeline-ref"
        ><Icon :name="refIcon" class="size-3.5 shrink-0" /><span class="truncate">{{ shortRef }}</span></a
      >
      <span v-else class="inline-flex min-w-0 items-center gap-1.5" :title="refTitle" data-testid="pipeline-ref">
        <Icon :name="refIcon" class="size-3.5 shrink-0" /><span class="truncate">{{ shortRef }}</span>
      </span>
      <a
        class="inline-flex items-center gap-1.5 hover:text-foreground hover:underline"
        :href="pipeline.forge_url"
        target="_blank"
        rel="noopener noreferrer"
        :title="pipeline.commit"
        data-testid="pipeline-commit"
        ><Icon name="commit" class="size-3.5 shrink-0" /><span class="font-mono text-xs">{{
          pipeline.commit.slice(0, 7)
        }}</span></a
      >
      <span class="inline-flex items-center gap-1.5" :title="$t('repo.pipeline.duration')">
        <Icon name="duration" class="size-3.5 shrink-0" />{{ duration }}
      </span>
      <span class="inline-flex items-center gap-1.5" :title="$t('repo.pipeline.created', { created })">
        <Icon name="ph:clock" class="size-3.5 shrink-0" />{{ relativeAge }}
      </span>
      <span v-if="pipeline.author" class="inline-flex min-w-0 items-center gap-1.5">
        <UserAvatar
          :avatar-url="pipeline.author_avatar"
          :username="pipeline.author"
          :forge-id="repo.forge_id"
          size="sm"
        /><span class="truncate">{{ pipeline.author }}</span>
      </span>
    </template>
    <template #headerActions>
      <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2 pl-1 md:flex-nowrap md:justify-end md:pl-0">
        <!-- One order in every state: watch, then secondary, then primary, then overflow. -->
        <div v-if="!isPhone" class="flex shrink-0 items-center gap-2" data-testid="pipeline-actions">
          <WatchPopover v-if="canWatch" :repo-id="repo.id" :pipeline="pipeline" />
          <template v-if="canOperate">
            <Button
              v-if="!canCancel"
              class="shrink-0 py-0! relative"
              data-testid="pipeline-restart"
              :variant="isFinishedWithoutSuccess ? 'default' : 'outline'"
              size="sm"
              :disabled="isRestartingPipeline || Boolean(loadError)"
              :aria-busy="isRestartingPipeline"
              @click="restartPipeline"
            >
              <span :class="{ invisible: isRestartingPipeline }">{{ $t('repo.pipeline.actions.restart') }}</span>
              <div v-if="isRestartingPipeline" class="absolute inset-0 flex items-center justify-center">
                <Icon name="spinner" class="size-5 animate-spin" />
              </div>
            </Button>
            <Button
              v-if="canCancel"
              class="shrink-0 py-0! relative"
              data-testid="pipeline-cancel"
              variant="destructive-outline"
              size="sm"
              :disabled="isCancelingPipeline"
              :aria-busy="isCancelingPipeline"
              @click="showCancelDialog = true"
            >
              <span :class="{ invisible: isCancelingPipeline }">{{ $t('repo.pipeline.actions.cancel') }}</span>
              <div v-if="isCancelingPipeline" class="absolute inset-0 flex items-center justify-center">
                <Icon name="spinner" class="size-5 animate-spin" />
              </div>
            </Button>
            <Button
              v-if="canDeploy"
              class="shrink-0 py-0!"
              data-testid="pipeline-deploy"
              size="sm"
              @click="showDeployPipelinePopup = true"
            >
              {{ $t('repo.pipeline.actions.deploy') }}
            </Button>
            <DropdownMenu v-if="canCancel">
              <DropdownMenuTrigger as-child>
                <IconButton
                  icon="dots"
                  class="shrink-0"
                  data-testid="pipeline-more-actions"
                  :title="$t('repo.pipeline.actions.more')"
                  :is-loading="isRestartingPipeline"
                />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem
                  class="gap-2"
                  data-testid="pipeline-restart"
                  :disabled="Boolean(loadError)"
                  @select="restartPipeline"
                >
                  <Icon name="solar:restart-bold" class="size-4" />
                  {{ $t('repo.pipeline.actions.restart') }}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </template>
        </div>
      </div>
    </template>
    <template v-if="isPhone" #toolbar>
      <div
        class="-mx-3 -mt-3 flex min-h-[44px] items-center gap-1 border-b border-border bg-background pr-3 sm:-mx-4"
        data-testid="pipeline-identity"
      >
        <IconButton icon="back" class="size-[44px] shrink-0" :title="$t('back')" @click="goBack" />
        <router-link
          :to="repoListRoute"
          class="flex min-h-0! min-w-0 flex-1 flex-col justify-center py-0.5"
          data-testid="pipeline-identity-title"
          :title="message"
        >
          <h1 class="line-clamp-2 text-sm leading-tight font-medium text-foreground">{{ shortMessage }}</h1>
          <span class="flex min-w-0 items-center gap-1 text-xs leading-tight text-muted-foreground">
            <PipelineStatusIcon :status="pipeline.status" size="0.75rem" class="flex shrink-0" />
            <span class="truncate">{{ repo.name }}</span>
            <span class="shrink-0 tabular-nums">#{{ pipelineId }}</span>
          </span>
        </router-link>
        <WatchPopover v-if="canWatch" compact :repo-id="repo.id" :pipeline="pipeline" />
        <template v-if="canOperate">
          <PipelineCompactAction
            v-if="!canCancel"
            data-testid="pipeline-identity-restart"
            :label="$t('repo.pipeline.actions.restart')"
            :variant="isFinishedWithoutSuccess ? 'default' : 'outline'"
            :loading="isRestartingPipeline"
            :disabled="Boolean(loadError)"
            @click="restartPipeline"
          />
          <PipelineCompactAction
            v-if="canCancel"
            data-testid="pipeline-identity-cancel"
            variant="destructive-outline"
            :label="$t('repo.pipeline.actions.cancel')"
            :loading="isCancelingPipeline"
            @click="showCancelDialog = true"
          />
          <Icon
            v-if="canCancel && isRestartingPipeline"
            name="spinner"
            class="size-4 shrink-0 animate-spin text-muted-foreground"
            data-testid="pipeline-identity-restarting"
            :aria-label="$t('repo.pipeline.actions.restart')"
          />
        </template>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <PipelineCompactAction
              data-testid="pipeline-identity-sections"
              variant="outline"
              chevron
              :label="currentSection?.title ?? $t('repo.pipeline.sections')"
              :aria-label="$t('repo.pipeline.sections_current', { section: currentSection?.title ?? '' })"
            />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" class="min-w-44" data-testid="pipeline-identity-sections-menu">
            <DropdownMenuItem v-for="section in sections" :key="section.key" as-child>
              <router-link
                :to="section.to"
                class="flex min-h-10 w-full cursor-pointer items-center gap-2"
                exact-active-class="bg-accent"
              >
                <Icon :name="section.icon" size="1rem" class="shrink-0" :class="section.iconClass" />
                <span class="min-w-0 flex-1 truncate">{{ section.title }}</span>
                <CountBadge v-if="section.count" :value="section.count" />
              </router-link>
            </DropdownMenuItem>
            <template v-if="canOperate && (canCancel || canDeploy)">
              <DropdownMenuSeparator />
              <DropdownMenuItem
                v-if="canCancel"
                class="min-h-10 gap-2"
                data-testid="pipeline-identity-restart"
                :disabled="isRestartingPipeline || Boolean(loadError)"
                @select="restartPipeline"
              >
                <Icon name="solar:restart-bold" class="size-4" />
                {{ $t('repo.pipeline.actions.restart') }}
              </DropdownMenuItem>
              <DropdownMenuItem
                v-if="canDeploy"
                class="min-h-10 gap-2"
                data-testid="pipeline-identity-deploy"
                @select="showDeployPipelinePopup = true"
              >
                <Icon name="deployment" class="size-4" />
                {{ $t('repo.pipeline.actions.deploy') }}
              </DropdownMenuItem>
            </template>
            <DropdownMenuSeparator />
            <DropdownMenuLabel
              class="flex min-w-0 items-center gap-3 text-xs font-normal text-muted-foreground"
              data-testid="pipeline-meta-compact"
              :title="$t('repo.pipeline.created', { created })"
            >
              <span class="truncate">{{ relativeAge }}</span>
              <span class="flex shrink-0 items-center gap-0.5 tabular-nums"
                ><Icon name="duration" class="size-3 shrink-0" />{{ duration }}</span
              >
            </DropdownMenuLabel>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </template>
    <Tab
      v-for="section in sections"
      :key="section.key"
      icon-size="1rem"
      :to="section.to"
      :title="section.title"
      :icon="section.iconClass ? section.icon : undefined"
      :icon-class="section.iconClass"
      :count="section.count"
    />
    <div v-if="loadError && hasFullRecord" class="shrink-0 px-3 pt-3 md:px-4">
      <ErrorState compact :error="loadError" :retrying="isLoadingPipeline" @retry="loadPipeline" />
    </div>
    <OpenInAppBanner v-if="route.name === 'repo-pipeline'" />
    <router-view />
    <DeployPipelinePopup
      :pipeline-number="pipelineId"
      :open="showDeployPipelinePopup"
      @close="showDeployPipelinePopup = false"
    />
    <PipelineCancelDialog
      v-model:open="showCancelDialog"
      :pipeline-number="pipelineId"
      :pending="isCancelingPipeline"
      @confirm="cancelPipeline"
    />
  </Scaffold>
  <Scaffold v-else-if="loadError" enable-tabs :go-back="goBack">
    <template #breadcrumb>
      <PageBreadcrumb :items="[{ label: repo.owner }, { label: repo.name, to: repoListRoute }]" />
    </template>
    <template #title>{{ $t('repo.pipeline.pipeline', { pipelineId }) }}</template>
    <Tab v-for="section in sections" :key="section.key" :to="section.to" :title="section.title" />
    <ErrorState
      :error="loadError"
      :title="$t('page_state.pipeline_load_failed', { pipelineId })"
      :retrying="isLoadingPipeline"
      @retry="loadPipeline"
    />
  </Scaffold>
  <template v-else>
    <h1 class="sr-only">{{ $t('repo.pipeline.pipeline', { pipelineId }) }}</h1>
    <PipelinePageSkeleton
      aria-hidden="true"
      :repo="repo"
      :pipeline-id="pipelineId"
      :message="pipeline ? shortMessage : undefined"
      :status="pipeline?.status"
    />
  </template>
</template>

<script lang="ts" setup>
import { useMediaQuery } from '@vueuse/core';
import { computed, onBeforeUnmount, onMounted, ref, toRef, watch } from 'vue';
import type { Ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import type { RouteLocationRaw } from 'vue-router';

import { Button } from '~/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import CountBadge from '~/components/atomic/CountBadge.vue';
import Icon from '~/components/atomic/Icon.vue';
import type { IconNames } from '~/components/atomic/Icon.types';
import IconButton from '~/components/atomic/IconButton.vue';
import PageBreadcrumb from '~/components/layout/scaffold/PageBreadcrumb.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import DeployPipelinePopup from '~/components/layout/popups/DeployPipelinePopup.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import Tab from '~/components/layout/scaffold/Tab.vue';
import OpenInAppBanner from '~/components/repo/pipeline/OpenInAppBanner.vue';
import PipelineCancelDialog from '~/components/repo/pipeline/PipelineCancelDialog.vue';
import PipelineCompactAction from '~/components/repo/pipeline/PipelineCompactAction.vue';
import PipelinePageSkeleton from '~/components/repo/pipeline/PipelinePageSkeleton.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import UserAvatar from '~/components/user/UserAvatar.vue';
import { findFirstFailedStep } from '~/components/repo/pipeline/failed-step';
import {
  normalizePipelineRef,
  usePipelineEventLabel,
  pipelineStatusBadgeClass,
  useListPipeline,
  usePipelineStatusLabels,
} from '~/components/repo/pipeline/pipeline-status';
import { useFailureLine } from '~/components/repo/pipeline/useFailureLine';
import WatchPopover from '~/components/watch/WatchPopover.vue';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useAuthentication from '~/compositions/useAuthentication';
import { useFavicon } from '~/compositions/useFavicon';
import { provide, requiredInject } from '~/compositions/useInjectProvide';
import { useForges } from '~/compositions/useForges';
import useNotifications from '~/compositions/useNotifications';
import usePipeline from '~/compositions/usePipeline';
import { useRouteBack } from '~/compositions/useRouteBack';
import { announce } from '~/lib/announce';
import { isNotFoundError } from '~/lib/api/error-title';
import { pullRequestUrl, splitIssueRefs } from '~/lib/issue-refs';
import { watchKeyFor } from '~/lib/watchKey';
import { usePipelineStore } from '~/store/pipelines';
import { StepType } from '~/lib/api/types';
import type { Pipeline, PipelineConfig } from '~/lib/api/types';
import NotFound from '~/views/NotFound.vue';

const props = defineProps<{
  repoId: string;
  pipelineId: string;
  stepId?: string;
}>();

const SECTION_BY_ROUTE: Record<string, string> = {
  'repo-pipeline': 'tasks',
  'repo-pipeline-errors': 'errors',
  'repo-pipeline-config': 'config',
  'repo-pipeline-graph': 'graph',
  'repo-pipeline-changed-files': 'files',
  'repo-pipeline-artifacts': 'artifacts',
  'repo-pipeline-metadata': 'metadata',
};

const apiClient = useApiClient();
const route = useRoute();
const isPhone = useMediaQuery('(max-width: 47.99rem)');

// The step being looked at, so switching between the Tasks and DAG tabs keeps it.
const currentStepId = computed(() => {
  const value = route.name === 'repo-pipeline-graph' ? route.query.step : route.params.stepId;
  return typeof value === 'string' && value !== '' ? value : undefined;
});
const tasksTabTo = computed(() =>
  currentStepId.value ? { name: 'repo-pipeline', params: { stepId: currentStepId.value } } : { name: 'repo-pipeline' },
);
const graphTabTo = computed(() =>
  currentStepId.value
    ? { name: 'repo-pipeline-graph', query: { step: currentStepId.value } }
    : { name: 'repo-pipeline-graph' },
);
const router = useRouter();
const notifications = useNotifications();
const favicon = useFavicon();
const i18n = useI18n();
const { isAuthenticated } = useAuthentication();

const pipelineStore = usePipelineStore();
const pipelineId = toRef(props, 'pipelineId');
const _repoId = toRef(props, 'repoId');
const repositoryId = computed(() => Number.parseInt(_repoId.value, 10));
const repo = requiredInject('repo');
const repoPermissions = requiredInject('repo-permissions');
const listQuery = requiredInject('repo-list-query');
const repoListRoute = computed(() => ({ name: 'repo', query: listQuery.value }));

const pipeline = pipelineStore.getPipeline(repositoryId, pipelineId);
const { duration, created, message, shortMessage, prettyRef } = usePipeline(pipeline);
const statusLabels = usePipelineStatusLabels();
const eventLabel = usePipelineEventLabel();
const isPullRequest = computed(() => pipeline.value?.event?.startsWith('pull_request') ?? false);
// A pull request shows its number, with the branch it targets on hover.
const shortRef = computed(() => normalizePipelineRef(prettyRef.value));
const refTitle = computed(() => (isPullRequest.value ? pipeline.value?.branch : prettyRef.value));
const refIcon = computed<IconNames>(() => {
  const event = pipeline.value?.event ?? '';
  if (event.startsWith('pull_request')) return 'pull-request';
  if (event === 'tag' || event === 'release') return 'tag';
  return 'branch';
});
const { relativeAge } = useListPipeline(pipeline);
const { getForgeById } = useForges();
const titleSegments = computed(() =>
  splitIssueRefs(shortMessage.value, repo.value.forge_url, getForgeById(repo.value.forge_id)?.type),
);
const pullRequestHref = computed(() =>
  isPullRequest.value && pipeline.value
    ? pullRequestUrl(pipeline.value.ref, repo.value.forge_url, getForgeById(repo.value.forge_id)?.type)
    : undefined,
);
provide('pipeline', pipeline as Ref<Pipeline>); // can't be undefined because of v-if in template

// Only workflows declaring artifacts have the step, so other pipelines need no request.
const hasArtifactStep = computed(() =>
  pipeline.value?.workflows?.some((workflow) =>
    workflow.children?.some((step) => step.type === StepType.Cache && step.name.startsWith('upload-artifacts')),
  ),
);

const pipelineConfigs = ref<PipelineConfig[]>();
provide('pipeline-configs', pipelineConfigs);

const isLoadingPipeline = ref(true);
const isLoadingConfigs = ref(true);
const configsError = ref<unknown>();
const hasFullRecord = ref(false);

const failedStep = computed(() => findFirstFailedStep(pipeline.value));
const failure = useFailureLine(repositoryId, pipeline, failedStep);
const failureText = computed(() => failure.value?.explanation ?? failure.value?.line);
const failureTitle = computed(() => [failure.value?.line, failure.value?.explanation].filter(Boolean).join('\n'));
// The step list and the open log already state the failure, so the header stays quiet there.
const isOnFailingLog = computed(
  () =>
    route.name === 'repo-pipeline' &&
    (currentStepId.value === undefined || currentStepId.value === String(failedStep.value?.pid)),
);
const canOperate = computed(() => repoPermissions.value?.push && pipeline.value?.status !== 'blocked');
const canCancel = computed(() => pipeline.value?.status === 'pending' || pipeline.value?.status === 'running');
const canPull = computed(() => isAuthenticated && repoPermissions.value?.pull);
const canWatch = computed(() => canPull.value && pipeline.value && watchKeyFor(pipeline.value));
const canDeploy = computed(() => pipeline.value?.status === 'success' && repo.value.allow_deploy);
// Restarting is what a run that ended badly calls for. Otherwise it takes a back
// seat to cancelling a live run or deploying a good one.
const isFinishedWithoutSuccess = computed(() =>
  ['failure', 'error', 'killed', 'declined', 'skipped'].includes(pipeline.value?.status ?? ''),
);

watch(
  pipeline,
  () => {
    favicon.updateStatus(pipeline.value?.status);
  },
  { immediate: true },
);

interface PipelineSection {
  key: string;
  to: RouteLocationRaw;
  title: string;
  icon: IconNames;
  iconClass?: string;
  count?: number;
}

const sections = computed<PipelineSection[]>(() => {
  const errors = pipeline.value?.errors ?? [];
  const changedFiles = pipeline.value?.changed_files ?? [];
  const hasError = errors.some((e) => !e.is_warning);
  return [
    { key: 'tasks', to: tasksTabTo.value, title: i18n.t('repo.pipeline.tasks'), icon: 'ph:list-checks' },
    ...(errors.length > 0
      ? [
          {
            key: 'errors',
            to: { name: 'repo-pipeline-errors' },
            title: hasError ? i18n.t('repo.pipeline.errors') : i18n.t('repo.pipeline.warnings'),
            icon: 'alert' as const,
            iconClass: hasError ? 'text-destructive' : 'text-warning',
            count: errors.length,
          },
        ]
      : []),
    {
      key: 'config',
      to: { name: 'repo-pipeline-config' },
      title: i18n.t('repo.pipeline.config'),
      icon: 'file-cog-outline',
    },
    { key: 'graph', to: graphTabTo.value, title: i18n.t('repo.pipeline.graph.title'), icon: 'tasks' },
    ...(changedFiles.length > 0
      ? [
          {
            key: 'files',
            to: { name: 'repo-pipeline-changed-files' },
            title: i18n.t('repo.pipeline.files'),
            icon: 'file-edit-outline' as const,
            count: changedFiles.length,
          },
        ]
      : []),
    ...(hasArtifactStep.value
      ? [
          {
            key: 'artifacts',
            to: { name: 'repo-pipeline-artifacts' },
            title: i18n.t('repo.pipeline.artifacts.title'),
            icon: 'download' as const,
          },
        ]
      : []),
    ...(repoPermissions.value?.push
      ? [
          {
            key: 'metadata',
            to: { name: 'repo-pipeline-metadata' },
            title: i18n.t('repo.pipeline.metadata.title'),
            icon: 'info-outline' as const,
          },
        ]
      : []),
  ];
});

const currentSection = computed(() =>
  sections.value.find((section) => section.key === SECTION_BY_ROUTE[String(route.name)]),
);

const showDeployPipelinePopup = ref(false);
const showCancelDialog = ref(false);

// The run can finish on its own while the question is open, which leaves nothing to cancel.
watch(canCancel, (cancelable) => {
  if (!cancelable) {
    showCancelDialog.value = false;
  }
});

const loadError = ref<unknown>();
const pipelineNumber = computed(() => Number.parseInt(pipelineId.value, 10));
const notFound = computed(() => Number.isNaN(pipelineNumber.value) || isNotFoundError(loadError.value));

// Only the latest load may report: the route can move on while a request is running.
let loadGeneration = 0;

async function loadConfigs(): Promise<void> {
  const generation = loadGeneration;
  isLoadingConfigs.value = true;
  configsError.value = undefined;
  try {
    // The API answers `null` for a pipeline without stored configs.
    const configs = await apiClient.getPipelineConfig(repo.value.id, pipelineNumber.value, { silent: true });
    if (generation === loadGeneration) {
      pipelineConfigs.value = configs ?? [];
    }
  } catch (error) {
    if (generation === loadGeneration) {
      configsError.value = error;
    }
  } finally {
    if (generation === loadGeneration) {
      isLoadingConfigs.value = false;
    }
  }
}

async function loadPipeline(): Promise<void> {
  if (!repo) {
    throw new Error('Unexpected: Repo is undefined');
  }

  loadGeneration += 1;
  const generation = loadGeneration;
  loadError.value = undefined;
  if (Number.isNaN(pipelineNumber.value)) {
    isLoadingPipeline.value = false;
    return;
  }

  isLoadingPipeline.value = true;
  try {
    await pipelineStore.loadPipeline(repo.value.id, pipelineNumber.value, { silent: true });
  } catch (error) {
    if (generation === loadGeneration) {
      loadError.value = error;
      configsError.value = error;
      isLoadingPipeline.value = false;
      isLoadingConfigs.value = false;
    }
    return;
  }

  if (generation !== loadGeneration) {
    return;
  }
  hasFullRecord.value = true;
  isLoadingPipeline.value = false;

  if (!pipeline.value?.number) {
    throw new Error('Unexpected: Pipeline number not found');
  }

  await loadConfigs();
}

provide('pipeline-load', {
  loaded: hasFullRecord,
  loading: isLoadingPipeline,
  error: loadError,
  reload: loadPipeline,
  configsLoading: isLoadingConfigs,
  configsError,
  reloadConfigs: loadConfigs,
});

const { doSubmit: cancelPipeline, isLoading: isCancelingPipeline } = useAsyncAction(async () => {
  if (!repo) {
    throw new Error('Unexpected: Repo is undefined');
  }

  if (!pipeline.value?.number) {
    throw new Error('Unexpected: Pipeline number not found');
  }

  await apiClient.cancelPipeline(repo.value.id, pipeline.value.number);
  showCancelDialog.value = false;
  announce(i18n.t('repo.pipeline.actions.notify_text_cancel_success'));
});

let hasLeftPage = false;

const { doSubmit: restartPipeline, isLoading: isRestartingPipeline } = useAsyncAction(async () => {
  if (!repo) {
    throw new Error('Unexpected: Repo is undefined');
  }

  const restartedFrom = pipelineId.value;
  const newPipeline = await apiClient.restartPipeline(repo.value.id, restartedFrom, { fork: true });
  const message = i18n.t('repo.pipeline.actions.notify_text_restart_success');
  // The page stays usable during the request, so the reader may have moved on by now.
  if (hasLeftPage || pipelineId.value !== restartedFrom) {
    notifications.notify({ title: message, type: 'success' });
    return;
  }
  announce(message);
  await router.push({
    name: 'repo-pipeline',
    params: { pipelineId: newPipeline.number },
  });
});

onMounted(loadPipeline);
watch([repositoryId, pipelineId], () => {
  pipelineConfigs.value = undefined;
  hasFullRecord.value = false;
  configsError.value = undefined;
  return loadPipeline();
});
// Refetch when the SSE connection comes back from a drop — events broadcast during
// the disconnect were lost, so the store may be missing state transitions for this
// pipeline.
watch(
  () => pipelineStore.sseConnectionId,
  () => {
    void loadPipeline();
  },
);
onBeforeUnmount(() => {
  hasLeftPage = true;
  favicon.updateStatus('default');
});

const goBack = useRouteBack(repoListRoute);
</script>
