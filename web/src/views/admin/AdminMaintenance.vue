<template>
  <Settings :title="$t('admin.settings.maintenance.maintenance')" :description="$t('admin.settings.maintenance.desc')">
    <div class="space-y-6">
      <ErrorState
        v-if="configLoadError"
        compact
        :error="configLoadError"
        :title="$t('admin.settings.maintenance.load_failed')"
        @retry="loadData(true)"
      />

      <div class="rounded-md border">
        <Table stacked>
          <TableHeader>
            <TableRow>
              <TableHead>{{ $t('admin.settings.maintenance.job') }}</TableHead>
              <TableHead class="w-44">{{ $t('admin.settings.maintenance.schedule') }}</TableHead>
              <TableHead class="w-20">{{ $t('admin.settings.maintenance.enabled') }}</TableHead>
              <TableHead class="w-16">{{ $t('admin.settings.maintenance.total_runs') }}</TableHead>
              <TableHead class="w-44">{{ $t('admin.settings.maintenance.last_run') }}</TableHead>
              <TableHead v-if="canWrite" class="w-28" />
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="job in jobs" :key="job.action" data-testid="maintenance-job">
              <TableCell class="whitespace-normal">
                <div class="min-w-0">
                  <div class="font-medium">{{ actionTitles[job.action] }}</div>
                  <p class="text-xs text-muted-foreground">{{ job.description }}</p>
                  <p v-if="job.envManaged" class="text-xs text-muted-foreground" data-testid="maintenance-env-managed">
                    {{ $t('admin.settings.maintenance.env_vars_set_tooltip') }}
                  </p>
                </div>
              </TableCell>
              <TableCell>
                <div class="grid min-w-0 grow gap-1">
                  <Input
                    v-model="job.config.schedule"
                    class="h-8"
                    :aria-label="`${actionTitles[job.action]}: ${$t('admin.settings.maintenance.schedule')}`"
                    :placeholder="$t('admin.settings.maintenance.schedule_placeholder')"
                    :disabled="!canEdit || job.envManaged"
                  />
                  <Input
                    v-if="job.action === 'docker'"
                    v-model="dockerStaleThresholdDisplay"
                    class="h-8"
                    :placeholder="$t('admin.settings.maintenance.stale_threshold')"
                    :aria-label="$t('admin.settings.maintenance.stale_threshold')"
                    :disabled="!canEdit"
                    :title="$t('admin.settings.maintenance.stale_threshold_desc')"
                  />
                  <label
                    v-if="job.action === 'kubernetes'"
                    class="flex items-center gap-2 text-xs text-muted-foreground"
                  >
                    <Checkbox
                      data-testid="maintenance-k8s-dry-run"
                      :checked="k8sCleanupDryRun"
                      :disabled="!canEdit || job.envManaged"
                      @update:checked="(value) => (k8sCleanupDryRun = value === true)"
                    />
                    {{ $t('admin.settings.maintenance.dry_run') }}
                  </label>
                </div>
              </TableCell>
              <TableCell>
                <Checkbox
                  :aria-label="`${actionTitles[job.action]}: ${$t('admin.settings.maintenance.enabled')}`"
                  :checked="job.config.enabled"
                  :disabled="!canEdit || job.envManaged"
                  @update:checked="(value) => (job.config.enabled = value === true)"
                />
              </TableCell>
              <TableCell class="tabular-nums text-muted-foreground">{{ job.config.total_runs || 0 }}</TableCell>
              <TableCell class="whitespace-nowrap text-muted-foreground">{{ job.lastRun }}</TableCell>
              <TableCell v-if="canWrite" class="text-right">
                <Button
                  variant="outline"
                  size="sm"
                  :title="job.runTitle"
                  :disabled="job.running || !canEdit || (job.needsEnabled && !job.config.enabled)"
                  @click="jobToConfirm = job.action"
                >
                  <Icon
                    :name="job.running ? 'loading' : 'play-outline'"
                    class="mr-2 h-4 w-4"
                    :class="{ 'animate-spin': job.running }"
                  />
                  {{ $t('admin.settings.maintenance.run_now') }}
                </Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>

      <FormSaveBar
        v-if="canWrite"
        hide-when-clean
        can-discard
        :dirty="hasDirtyConfig"
        :count="dirtyJobCount"
        :saved-count="savedCount"
        :error="configSaveError"
        @discard="discardEdits"
      >
        <Button :disabled="isSavingConfigs || !canEdit" data-testid="maintenance-save" @click="saveConfigs">
          <Icon v-if="isSavingConfigs" name="loading" class="mr-2 h-4 w-4 animate-spin" />
          {{ $t('save') }}
        </Button>
      </FormSaveBar>

      <!-- Recent Logs -->
      <section v-if="logs.length > 0" class="space-y-3">
        <h2 class="heading-section">{{ $t('admin.settings.maintenance.recent_logs') }}</h2>
        <div class="rounded-md border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead sortable :sorted="sortedBy('run_time')" @sort="toggleSort('run_time')">{{
                  $t('admin.settings.maintenance.run_time')
                }}</TableHead>
                <TableHead sortable :sorted="sortedBy('name')" @sort="toggleSort('name')">{{
                  $t('admin.settings.maintenance.name')
                }}</TableHead>
                <TableHead class="text-center">{{ $t('admin.settings.maintenance.status_column') }}</TableHead>
                <TableHead sortable :sorted="sortedBy('duration')" @sort="toggleSort('duration')">{{
                  $t('admin.settings.maintenance.duration')
                }}</TableHead>
                <TableHead>{{ $t('admin.settings.maintenance.error') }}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="log in sortedRows" :key="log.id">
                <TableCell class="whitespace-nowrap">{{ formatDate(log.run_time) }}</TableCell>
                <TableCell class="whitespace-nowrap">{{ getOperationName(log) }}</TableCell>
                <TableCell class="text-center">
                  <div class="flex justify-center items-center">
                    <PipelineStatusIcon :status="log.success ? 'success' : 'error'" />
                  </div>
                </TableCell>
                <TableCell class="whitespace-nowrap">{{ formatDuration(log.duration) }}</TableCell>
                <TableCell v-if="log.error" class="whitespace-nowrap text-destructive">{{ log.error }}</TableCell>
                <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                <TableCell v-else class="text-muted-foreground">—</TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>
        <!-- Load More Button -->
        <div v-if="hasMoreLogs" class="mt-4 flex justify-center">
          <Button variant="outline" size="sm" :disabled="isLoadingMore" @click="loadMoreLogs">
            <Icon v-if="isLoadingMore" name="loading" class="h-4 w-4 animate-spin mr-2" />
            {{ $t('admin.settings.maintenance.load_more') }}
          </Button>
        </div>
      </section>

      <!-- Action Log Panel -->
      <section class="space-y-3">
        <div class="flex items-center justify-between gap-4">
          <div>
            <h2 class="heading-section">{{ $t('admin.settings.maintenance.action_log') }}</h2>
            <p class="text-sm text-muted-foreground">{{ $t('admin.settings.maintenance.recent_operations') }}</p>
          </div>
          <Button v-if="actionLogs.length > 0" variant="destructive-outline" size="sm" @click="clearActionLogs">
            <Icon name="trash" class="h-4 w-4 mr-2" />
            {{ $t('admin.settings.maintenance.wipe_log') }}
          </Button>
        </div>
        <Tabs v-model="activeActionTab" class="min-w-0">
          <TabsList class="mb-2" :aria-label="$t('admin.settings.maintenance.action_log')">
            <TabsTrigger v-for="action in actionTypes" :key="action" :value="action">
              {{ actionTitles[action] }}
            </TabsTrigger>
          </TabsList>
          <TabsContent v-for="action in actionTypes" :key="action" :value="action">
            <div class="bg-muted/50 border rounded-md p-4 max-h-96 overflow-auto">
              <div v-if="actionLogsByType[action].length === 0" class="text-center text-muted-foreground py-8">
                {{ $t('admin.settings.maintenance.no_action_logs') }}
              </div>
              <div v-else class="font-mono text-xs space-y-0.5 break-words">
                <div v-for="(log, index) in actionLogsByType[action]" :key="index" class="text-foreground/90">
                  {{ log }}
                </div>
              </div>
            </div>
          </TabsContent>
        </Tabs>
      </section>
    </div>

    <AlertDialog :open="jobToConfirm !== undefined" @update:open="(open) => !open && (jobToConfirm = undefined)">
      <AlertDialogContent v-if="confirmedJob">
        <AlertDialogHeader>
          <AlertDialogTitle>{{
            $t('admin.settings.maintenance.confirm.title', { job: actionTitles[confirmedJob.action] })
          }}</AlertDialogTitle>
          <AlertDialogDescription>{{ confirmedJob.description }}</AlertDialogDescription>
        </AlertDialogHeader>
        <div v-if="confirmedJob.dryRun" class="flex items-start gap-3">
          <Checkbox
            id="maintenance-dry-run"
            data-testid="maintenance-confirm-dry-run"
            :checked="confirmedJob.dryRun.value"
            @update:checked="(v) => setConfirmedDryRun(v === true)"
          />
          <Label for="maintenance-dry-run" class="cursor-pointer font-normal">
            {{ $t('admin.settings.maintenance.confirm.dry_run') }}
          </Label>
        </div>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction
            :variant="confirmedJob.removesData && !confirmedJob.dryRun?.value ? 'destructive' : 'default'"
            data-testid="maintenance-confirm-run"
            :action="confirmedJob.run"
          >
            {{
              confirmedJob.dryRun?.value
                ? $t('admin.settings.maintenance.confirm.run_dry')
                : $t('admin.settings.maintenance.run_now')
            }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>

    <DiscardChangesDialog v-model:open="confirmOpen" @discard="discard" />
  </Settings>
</template>

<script lang="ts" setup>
import type { Ref } from 'vue';
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import DiscardChangesDialog from '~/components/layout/DiscardChangesDialog.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import FormSaveBar from '~/components/layout/FormSaveBar.vue';
import Settings from '~/components/layout/Settings.vue';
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
import { Checkbox } from '~/components/ui/checkbox';
import { Input } from '~/components/ui/input';
import { Label } from '~/components/ui/label';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow, useTableSort } from '~/components/ui/table';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '~/components/ui/tabs';
import useApiClient from '~/compositions/useApiClient';
import { useDate } from '~/compositions/useDate';
import { useRouteDirtyGuard } from '~/compositions/useDirtyGuard';
import useNotifications from '~/compositions/useNotifications';
import usePermissions from '~/compositions/usePermissions';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { announce } from '~/lib/announce';
import { apiErrorMessage } from '~/lib/api/error-title';
import type { MaintenanceConfig, MaintenanceLog, MaintenanceOperationConfig, MaintenanceStats } from '~/lib/api/types';

const DURATION_REGEX = /^(\d+(?:\.\d+)?)\s*([dhms])?$/i;
const SIZE_BEFORE_REGEX = /Before: ([\d.]+) MB/;
const SIZE_AFTER_REGEX = /After: ([\d.]+) MB/;
const SIZE_SAVED_REGEX = /Saved: ([\d.]+) MB/;
const TOTAL_AGENTS_REGEX = /Total agents: (\d+)/;
const STALE_FOUND_REGEX = /Stale found: (\d+)/;
const DELETED_REGEX = /Deleted: (\d+)/;
const DOCKER_AGENT_REGEX = /Agent: ([^ ]+)/;
const DOCKER_CONTAINERS_REGEX = /Containers: found=(\d+) removed=(\d+)/;
const DOCKER_NETWORKS_REGEX = /Networks: found=(\d+) removed=(\d+)/;
const DOCKER_VOLUMES_REGEX = /Volumes: found=(\d+) removed=(\d+)/;
const K8S_RESOURCES_FOUND_REGEX = /Resources found: (\d+)/;
const K8S_SERVICES_REGEX = /Services: (\d+)/;
const K8S_PVCS_REGEX = /PVCs: (\d+)/;
const K8S_SECRETS_REGEX = /Secrets: (\d+)/;
const K8S_FAILED_REGEX = /Failed: (\d+)/;
const K8S_WOULD_DELETE_REGEX = /Would delete: (\d+)/;

const apiClient = useApiClient();
const notifications = useNotifications();
// Saving the configuration and running an operation need maintenance:write; maintenance:read only shows the page.
const { can } = usePermissions();
const canWrite = computed(() => can('maintenance:write'));
// A config that failed to load shows defaults, so nothing may act on it until a reload succeeds.
const configLoadError = ref<unknown>();
const canEdit = computed(() => canWrite.value && !configLoadError.value);
const { toLocaleString } = useDate();
const { t } = useI18n();

// Utility function to format duration
const formatDuration = (durationMs: number) => {
  if (durationMs < 1000) {
    return `${durationMs}ms`;
  } else if (durationMs < 60000) {
    return `${(durationMs / 1000).toFixed(1)}s`;
  } else if (durationMs < 3600000) {
    return `${(durationMs / 60000).toFixed(1)}m`;
  } else {
    return `${(durationMs / 3600000).toFixed(1)}h`;
  }
};

const config = ref<MaintenanceConfig>({
  id: 0,
  action_type: 'vacuum',
  enabled: false,
  schedule: '0 5 * * *',
  total_runs: 0,
  successful_runs: 0,
  last_run: '',
  last_run_success: false,
  last_run_duration: 0,
  last_run_error: '',
  created: 0,
  updated: 0,
  kubernetes_cleanup_available: false,
  docker_cleanup_available: false,
  env_vars_set: false,
});

// Single log vacuum operation configuration
const vacuumLogTableConfig = ref<MaintenanceOperationConfig>({
  id: 0,
  operation: 'vacuumLogTable',
  enabled: true,
  schedule: '0 5 * * *',
  total_runs: 0,
  last_run: '',
  created: 0,
  updated: 0,
});

// Kubernetes cleanup operation configuration
const kubernetesCleanupConfig = ref<MaintenanceOperationConfig>({
  id: 0,
  operation: 'kubernetesCleanup',
  enabled: false,
  schedule: '0 5 * * *',
  total_runs: 0,
  last_run: '',
  created: 0,
  updated: 0,
});

// Stale agent cleanup operation configuration
const staleAgentCleanupConfig = ref<MaintenanceOperationConfig>({
  id: 0,
  operation: 'staleAgentCleanup',
  enabled: true,
  schedule: '0 5 * * *',
  total_runs: 0,
  last_run: '',
  created: 0,
  updated: 0,
});

// Docker cleanup operation configuration
const dockerCleanupConfig = ref<MaintenanceOperationConfig & { stale_threshold?: number }>({
  id: 0,
  operation: 'dockerCleanup',
  enabled: false,
  schedule: '0 */1 * * *',
  total_runs: 0,
  last_run: '',
  created: 0,
  updated: 0,
  stale_threshold: 3600,
});
const dockerCleanupAvailable = ref(false);

// Orphaned data cleanup operation configuration
const orphanedDataCleanupConfig = ref<MaintenanceOperationConfig>({
  id: 0,
  operation: 'orphanedDataCleanup',
  enabled: true,
  schedule: '0 5 * * *',
  total_runs: 0,
  last_run: '',
  created: 0,
  updated: 0,
});

const isSavingOrphanedData = ref(false);
const isRunningOrphanedData = ref(false);
const orphanedDataDryRun = ref(false);
const orphanedDataEnvVarsSet = ref(false);

// Computed property to display stale threshold as human-readable duration
const dockerStaleThresholdDisplay = computed({
  get: () => {
    const seconds = dockerCleanupConfig.value.stale_threshold || 3600;
    if (seconds >= 86400) return `${seconds / 86400}d`;
    if (seconds >= 3600) return `${seconds / 3600}h`;
    if (seconds >= 60) return `${seconds / 60}m`;
    return `${seconds}s`;
  },
  set: (val: string) => {
    const match = val.match(DURATION_REGEX);
    if (match) {
      const num = Number.parseFloat(match[1]);
      const unit = (match[2] || 'h').toLowerCase();
      switch (unit) {
        case 'd':
          dockerCleanupConfig.value.stale_threshold = num * 86400;
          break;
        case 'h':
          dockerCleanupConfig.value.stale_threshold = num * 3600;
          break;
        case 'm':
          dockerCleanupConfig.value.stale_threshold = num * 60;
          break;
        case 's':
          dockerCleanupConfig.value.stale_threshold = num;
          break;
      }
    }
  },
});

const logs = ref<MaintenanceLog[]>([]);
const stats = ref<MaintenanceStats | null>(null);
const isSaving = ref(false);
const isRunning = ref(false);
const isSavingK8s = ref(false);
const isRunningK8sCleanup = ref(false);
const isSavingStaleAgent = ref(false);
const isRunningStaleAgentCleanup = ref(false);
const isSavingDocker = ref(false);
const isRunningDockerCleanup = ref(false);
const k8sCleanupDryRun = ref(false);
const savedK8sDryRun = ref(false);
const actionTypes = ['vacuum', 'stale_agent', 'kubernetes', 'docker', 'orphaned_data'] as const;
type ActionType = (typeof actionTypes)[number];
const actionTitles = computed(() => ({
  vacuum: t('admin.settings.maintenance.operations.vacuum_log_table'),
  stale_agent: t('admin.settings.maintenance.operations.stale_agent_cleanup'),
  kubernetes: t('admin.settings.maintenance.operations.kubernetes_cleanup'),
  docker: t('admin.settings.maintenance.operations.docker_cleanup'),
  orphaned_data: t('admin.settings.maintenance.operations.orphaned_data_cleanup'),
}));
const activeActionTab = ref<ActionType>('vacuum');
const actionLogsByType = ref<Record<ActionType, string[]>>({
  vacuum: [],
  stale_agent: [],
  kubernetes: [],
  docker: [],
  orphaned_data: [],
});
const actionLogs = computed(() => actionLogsByType.value[activeActionTab.value]);
const isLoadingMore = ref(false);
const logsLimit = ref(10);
const hasMoreLogs = ref(true);

const vacuumEnvVarsSet = ref(false);
const kubernetesEnvVarsSet = ref(false);
const staleAgentEnvVarsSet = ref(false);

// Clear action logs
const clearActionLogs = () => {
  actionLogsByType.value[activeActionTab.value] = [];
};

const formatLastRun = (lastRun: string) => {
  if (!lastRun) return t('admin.settings.maintenance.never');
  return toLocaleString(new Date(lastRun));
};

const formatLastK8sCleanup = () => {
  const k8sLog = logs.value.find((log) => log.details && log.details.includes('Kubernetes resource cleanup'));
  if (k8sLog) {
    return toLocaleString(new Date(k8sLog.run_time));
  }
  return t('admin.settings.maintenance.never');
};

const getOperationType = (log: MaintenanceLog): ActionType => {
  if (log.details) {
    // Check for various patterns that indicate Kubernetes cleanup
    if (
      log.details.includes('Kubernetes resource cleanup') ||
      log.details.includes('Kubernetes cleanup') ||
      log.details.includes('K8s cleanup') ||
      log.details.includes('kubernetes_cleanup')
    ) {
      return 'kubernetes';
    }
    // Check for stale agent cleanup
    if (log.details.includes('Stale agent cleanup') || log.details.includes('stale_agent_cleanup')) {
      return 'stale_agent';
    }
    // Check for Docker cleanup
    if (log.details.includes('Docker resource cleanup') || log.details.includes('docker_cleanup')) {
      return 'docker';
    }
    // Check for orphaned data cleanup
    if (log.details.includes('Orphaned data cleanup') || log.details.includes('orphaned_data_cleanup')) {
      return 'orphaned_data';
    }
  }
  return 'vacuum';
};

const getOperationName = (log: MaintenanceLog) => actionTitles.value[getOperationType(log)];
const { sortedRows, sortedBy, toggleSort } = useTableSort(logs, {
  run_time: (log) => log.run_time,
  name: (log) => getOperationName(log),
  duration: (log) => log.duration,
});

function configSnapshot(config: MaintenanceOperationConfig & { stale_threshold?: number }) {
  return JSON.stringify([config.enabled, config.schedule, config.stale_threshold]);
}

function currentConfigs(): Record<string, MaintenanceOperationConfig & { stale_threshold?: number }> {
  return {
    vacuum: vacuumLogTableConfig.value,
    kubernetes: kubernetesCleanupConfig.value,
    stale_agent: staleAgentCleanupConfig.value,
    docker: dockerCleanupConfig.value,
    orphaned_data: orphanedDataCleanupConfig.value,
  };
}

const savedConfigs = ref<Record<string, string>>({});

function rememberSavedConfigs() {
  savedConfigs.value = Object.fromEntries(
    Object.entries(currentConfigs()).map(([key, config]) => [key, configSnapshot(config)]),
  );
}

function isConfigDirty(key: string) {
  const saved = savedConfigs.value[key];
  if (key === 'kubernetes' && k8sCleanupDryRun.value !== savedK8sDryRun.value) return true;
  return saved !== undefined && configSnapshot(currentConfigs()[key]) !== saved;
}

const dirtyJobCount = computed(() => Object.keys(currentConfigs()).filter(isConfigDirty).length);
const hasDirtyConfig = computed(() => dirtyJobCount.value > 0);
const savedCount = ref(0);
const configSaveError = ref('');

// Jobs save side by side, so more than one can fail.
function reportConfigError(action: ActionType, error: unknown) {
  const failure = `${actionTitles.value[action]}: ${apiErrorMessage(error, t)}`;
  configSaveError.value = configSaveError.value ? `${configSaveError.value}; ${failure}` : failure;
}
const { confirmOpen, discard } = useRouteDirtyGuard(() => hasDirtyConfig.value);

function restoreEdits(edits: [string, object][]) {
  const configs = currentConfigs();
  edits.forEach(([key, edit]) => Object.assign(configs[key], edit));
}

const loadData = async (reset = false) => {
  try {
    if (reset) {
      logsLimit.value = 10;
      hasMoreLogs.value = true;
    }

    // Store previous logs to detect new scheduled executions
    const previousLogs = [...logs.value];

    // A reload while a job runs must not take unsaved edits with it.
    const edits = Object.entries(currentConfigs())
      .filter(([key]) => isConfigDirty(key))
      .map(([key, { enabled, schedule, stale_threshold }]): [string, object] => [
        key,
        { enabled, schedule, ...(stale_threshold === undefined ? {} : { stale_threshold }) },
      ]);

    let configFailure: unknown;

    // Load configs for each action separately, plus logs and stats
    const [
      vacuumConfigData,
      k8sConfigData,
      staleAgentConfigData,
      dockerConfigData,
      orphanedDataConfigData,
      logsData,
      statsData,
    ] = await Promise.all([
      apiClient.getMaintenanceConfigByAction('vacuum', { silent: true }).catch((error) => {
        console.error('Failed to load vacuum config:', error);
        configFailure ??= error;
        return null;
      }),
      apiClient.getMaintenanceConfigByAction('kubernetes_cleanup', { silent: true }).catch((error) => {
        console.error('Failed to load kubernetes cleanup config:', error);
        configFailure ??= error;
        return null;
      }),
      apiClient.getMaintenanceConfigByAction('stale_agent_cleanup', { silent: true }).catch((error) => {
        console.error('Failed to load stale agent cleanup config:', error);
        configFailure ??= error;
        return null;
      }),
      apiClient.getMaintenanceConfigByAction('docker_cleanup', { silent: true }).catch((error) => {
        console.error('Failed to load docker cleanup config:', error);
        configFailure ??= error;
        return null;
      }),
      apiClient.getMaintenanceConfigByAction('orphaned_data_cleanup', { silent: true }).catch((error) => {
        console.error('Failed to load orphaned data cleanup config:', error);
        configFailure ??= error;
        return null;
      }),
      apiClient.getMaintenanceLogs(logsLimit.value, { silent: true }).catch((error) => {
        console.error('Failed to load maintenance logs:', error);
        return [];
      }),
      apiClient.getMaintenanceStats({ silent: true }).catch((error) => {
        console.error('Failed to load maintenance stats:', error);
        return null;
      }),
    ]);

    if (vacuumConfigData) {
      vacuumLogTableConfig.value.enabled = vacuumConfigData.enabled;
      vacuumLogTableConfig.value.schedule = vacuumConfigData.schedule;
      vacuumLogTableConfig.value.operation = 'vacuumLogTable';
      vacuumLogTableConfig.value.id = vacuumConfigData.id;
      vacuumLogTableConfig.value.created = vacuumConfigData.created;
      vacuumLogTableConfig.value.updated = vacuumConfigData.updated;
      // Copy statistics fields
      vacuumLogTableConfig.value.total_runs = vacuumConfigData.total_runs || 0;
      vacuumLogTableConfig.value.last_run = vacuumConfigData.last_run || '';

      vacuumEnvVarsSet.value = vacuumConfigData.env_vars_set || false;
    } else {
      vacuumLogTableConfig.value = {
        id: 0,
        operation: 'vacuumLogTable',
        enabled: true,
        schedule: '0 5 * * *',
        total_runs: 0,
        last_run: '',
        created: 0,
        updated: 0,
      };
    }

    if (k8sConfigData) {
      kubernetesCleanupConfig.value.enabled = k8sConfigData.enabled;
      kubernetesCleanupConfig.value.schedule = k8sConfigData.schedule;
      kubernetesCleanupConfig.value.operation = 'kubernetesCleanup';
      kubernetesCleanupConfig.value.id = k8sConfigData.id;
      kubernetesCleanupConfig.value.created = k8sConfigData.created;
      kubernetesCleanupConfig.value.updated = k8sConfigData.updated;
      // Copy statistics fields
      kubernetesCleanupConfig.value.total_runs = k8sConfigData.total_runs || 0;
      kubernetesCleanupConfig.value.last_run = k8sConfigData.last_run || '';

      k8sCleanupDryRun.value = k8sConfigData.dry_run || false;
      savedK8sDryRun.value = k8sCleanupDryRun.value;

      // Set kubernetes_cleanup_available in global config
      config.value.kubernetes_cleanup_available = k8sConfigData.kubernetes_cleanup_available || false;

      // Set kubernetes-specific env vars flag
      kubernetesEnvVarsSet.value = k8sConfigData.env_vars_set || false;
    } else {
      kubernetesCleanupConfig.value = {
        id: 0,
        operation: 'kubernetesCleanup',
        enabled: false,
        schedule: '0 5 * * *',
        total_runs: 0,
        last_run: '',
        created: 0,
        updated: 0,
      };
    }

    if (staleAgentConfigData) {
      staleAgentCleanupConfig.value.enabled = staleAgentConfigData.enabled;
      staleAgentCleanupConfig.value.schedule = staleAgentConfigData.schedule;
      staleAgentCleanupConfig.value.operation = 'staleAgentCleanup';
      staleAgentCleanupConfig.value.id = staleAgentConfigData.id;
      staleAgentCleanupConfig.value.created = staleAgentConfigData.created;
      staleAgentCleanupConfig.value.updated = staleAgentConfigData.updated;
      // Copy statistics fields
      staleAgentCleanupConfig.value.total_runs = staleAgentConfigData.total_runs || 0;
      staleAgentCleanupConfig.value.last_run = staleAgentConfigData.last_run || '';

      staleAgentEnvVarsSet.value = staleAgentConfigData.env_vars_set || false;
    } else {
      staleAgentCleanupConfig.value = {
        id: 0,
        operation: 'staleAgentCleanup',
        enabled: true,
        schedule: '0 5 * * *',
        total_runs: 0,
        last_run: '',
        created: 0,
        updated: 0,
      };
    }

    if (dockerConfigData) {
      dockerCleanupConfig.value.enabled = dockerConfigData.enabled;
      dockerCleanupConfig.value.schedule = dockerConfigData.schedule;
      dockerCleanupConfig.value.operation = 'dockerCleanup';
      dockerCleanupConfig.value.id = dockerConfigData.id;
      dockerCleanupConfig.value.created = dockerConfigData.created;
      dockerCleanupConfig.value.updated = dockerConfigData.updated;
      dockerCleanupConfig.value.total_runs = dockerConfigData.total_runs || 0;
      dockerCleanupConfig.value.last_run = dockerConfigData.last_run || '';
      dockerCleanupConfig.value.stale_threshold = dockerConfigData.stale_threshold || 3600;
      dockerCleanupAvailable.value = dockerConfigData.docker_cleanup_available || false;
    }

    if (orphanedDataConfigData) {
      orphanedDataCleanupConfig.value.enabled = orphanedDataConfigData.enabled;
      orphanedDataCleanupConfig.value.schedule = orphanedDataConfigData.schedule;
      orphanedDataCleanupConfig.value.total_runs = orphanedDataConfigData.total_runs || 0;
      orphanedDataCleanupConfig.value.last_run = orphanedDataConfigData.last_run || '';
      orphanedDataCleanupConfig.value.id = orphanedDataConfigData.id;
      orphanedDataCleanupConfig.value.created = orphanedDataConfigData.created;
      orphanedDataCleanupConfig.value.updated = orphanedDataConfigData.updated;
      orphanedDataEnvVarsSet.value = orphanedDataConfigData.env_vars_set || false;
    }

    configLoadError.value = configFailure;
    rememberSavedConfigs();
    restoreEdits(edits);
    logs.value = logsData || [];
    hasMoreLogs.value = (logsData || []).length === logsLimit.value;
    stats.value = statsData;

    // Generate action logs for new scheduled executions or initial page load
    let logsToProcess: MaintenanceLog[] = [];

    if (!reset && previousLogs.length > 0 && logsData && logsData.length > 0) {
      // Find new logs that weren't in the previous logs (for periodic updates)
      logsToProcess = logsData.filter((newLog) => !previousLogs.some((prevLog) => prevLog.id === newLog.id));
    } else if (reset && logsData && logsData.length > 0) {
      // Initial page load or manual refresh - generate action logs for recent logs
      // Clear existing action logs to avoid duplicates
      for (const action of actionTypes) actionLogsByType.value[action] = [];
      // Rebuild each action from the fetched history, oldest first.
      logsToProcess = logsData.toReversed();
    }

    if (logsToProcess.length > 0) {
      // Add action log entries for processed logs
      for (const newLog of logsToProcess) {
        const logTime = toLocaleString(new Date(newLog.run_time));
        const jobTitle = getOperationName(newLog);
        const operationLogs = actionLogsByType.value[getOperationType(newLog)];

        // Add divider for new scheduled run
        if (operationLogs.length > 0) {
          operationLogs.unshift(`[${logTime}] [${jobTitle}] ${'─'.repeat(30)}`);
        }

        // Determine if this was a manual or scheduled run
        const triggerType = newLog.details?.includes('Trigger: Manual') ? 'Manual' : 'Scheduled';

        operationLogs.unshift(`[${logTime}] [${jobTitle}] ${triggerType} maintenance execution detected`);

        if (newLog.success) {
          operationLogs.unshift(
            `[${logTime}] [${jobTitle}] ✅ Operation completed in ${formatDuration(newLog.duration)}`,
          );

          if (newLog.details) {
            // Parse operation details
            const operations = [];
            if (newLog.details.includes('VACUUM')) {
              operations.push('VACUUM');
            }
            if (newLog.details.includes('OPTIMIZE')) {
              operations.push('OPTIMIZE');
            }
            if (newLog.details.includes('ANALYZE')) {
              operations.push('ANALYZE');
            }

            if (operations.length > 0) {
              operationLogs.unshift(`[${logTime}] [${jobTitle}] Operations performed: ${operations.join(', ')}`);
            }

            // Check if size information is available in details
            const beforeMatch = newLog.details.match(SIZE_BEFORE_REGEX);
            const afterMatch = newLog.details.match(SIZE_AFTER_REGEX);
            const savedMatch = newLog.details.match(SIZE_SAVED_REGEX);

            if (beforeMatch && afterMatch) {
              operationLogs.unshift(`[${logTime}] [${jobTitle}] Table size before: ${beforeMatch[1]} MB`);
              operationLogs.unshift(`[${logTime}] [${jobTitle}] Table size after: ${afterMatch[1]} MB`);
              if (savedMatch && Number.parseFloat(savedMatch[1]) > 0) {
                operationLogs.unshift(`[${logTime}] [${jobTitle}] Space reclaimed: ${savedMatch[1]} MB`);
              } else {
                operationLogs.unshift(`[${logTime}] [${jobTitle}] Space reclaimed: 0.00 MB`);
              }
            }

            // Parse Stale agent cleanup details
            if (newLog.details.includes('Stale agent cleanup')) {
              const totalAgentsMatch = newLog.details.match(TOTAL_AGENTS_REGEX);
              const staleFoundMatch = newLog.details.match(STALE_FOUND_REGEX);
              const deletedMatch = newLog.details.match(DELETED_REGEX);

              if (totalAgentsMatch) {
                const totalAgents = Number.parseInt(totalAgentsMatch[1]);
                const staleFound = staleFoundMatch ? Number.parseInt(staleFoundMatch[1]) : 0;
                const deleted = deletedMatch ? Number.parseInt(deletedMatch[1]) : 0;

                operationLogs.unshift(`[${logTime}] [${jobTitle}] Total agents: ${totalAgents}`);

                if (staleFound === 0) {
                  operationLogs.unshift(`[${logTime}] [${jobTitle}] No stale agents found - all agents are active!`);
                } else {
                  operationLogs.unshift(`[${logTime}] [${jobTitle}] Found ${staleFound} stale agents`);

                  if (deleted > 0) {
                    operationLogs.unshift(`[${logTime}] [${jobTitle}] Successfully deleted ${deleted} stale agents`);
                  }

                  if (staleFound > deleted) {
                    const failed = staleFound - deleted;
                    operationLogs.unshift(`[${logTime}] [${jobTitle}] Failed to delete ${failed} agents`);
                  }
                }
              }
            }

            // Parse Docker cleanup details
            if (newLog.details.includes('Docker resource cleanup')) {
              const agentMatch = newLog.details.match(DOCKER_AGENT_REGEX);
              const agentInfo = agentMatch ? ` (agent: ${agentMatch[1]})` : '';
              const containersMatch = newLog.details.match(DOCKER_CONTAINERS_REGEX);
              const networksMatch = newLog.details.match(DOCKER_NETWORKS_REGEX);
              const volumesMatch = newLog.details.match(DOCKER_VOLUMES_REGEX);

              const parts = [];
              if (containersMatch) parts.push(`Containers: ${containersMatch[2]}/${containersMatch[1]} removed`);
              if (networksMatch) parts.push(`Networks: ${networksMatch[2]}/${networksMatch[1]} removed`);
              if (volumesMatch) parts.push(`Volumes: ${volumesMatch[2]}/${volumesMatch[1]} removed`);

              if (parts.length > 0) {
                operationLogs.unshift(`[${logTime}] [${jobTitle}] ${parts.join(', ')}${agentInfo}`);
              } else {
                operationLogs.unshift(`[${logTime}] [${jobTitle}] No stale resources found${agentInfo}`);
              }
            }

            // Parse Kubernetes cleanup details
            if (newLog.details.includes('Kubernetes resource cleanup')) {
              const resourcesFoundMatch = newLog.details.match(K8S_RESOURCES_FOUND_REGEX);
              const servicesMatch = newLog.details.match(K8S_SERVICES_REGEX);
              const pvcsMatch = newLog.details.match(K8S_PVCS_REGEX);
              const secretsMatch = newLog.details.match(K8S_SECRETS_REGEX);
              const deletedMatch = newLog.details.match(DELETED_REGEX);
              const failedMatch = newLog.details.match(K8S_FAILED_REGEX);
              const wouldDeleteMatch = newLog.details.match(K8S_WOULD_DELETE_REGEX);

              if (newLog.details.includes('No stale resources found')) {
                operationLogs.unshift(`[${logTime}] [${jobTitle}] No stale resources found - all clean!`);
              } else if (resourcesFoundMatch) {
                const totalFound = Number.parseInt(resourcesFoundMatch[1]);
                const services = servicesMatch ? Number.parseInt(servicesMatch[1]) : 0;
                const pvcs = pvcsMatch ? Number.parseInt(pvcsMatch[1]) : 0;
                const secrets = secretsMatch ? Number.parseInt(secretsMatch[1]) : 0;

                operationLogs.unshift(
                  `[${logTime}] [${jobTitle}] Found ${totalFound} stale resources: ${services} services, ${pvcs} PVCs, ${secrets} secrets`,
                );

                if (wouldDeleteMatch) {
                  const wouldDelete = Number.parseInt(wouldDeleteMatch[1]);
                  operationLogs.unshift(`[${logTime}] [${jobTitle}] Dry run - would delete ${wouldDelete} resources`);
                } else if (deletedMatch) {
                  const deleted = Number.parseInt(deletedMatch[1]);
                  operationLogs.unshift(`[${logTime}] [${jobTitle}] Successfully deleted ${deleted} stale resources`);

                  if (failedMatch) {
                    const failed = Number.parseInt(failedMatch[1]);
                    if (failed > 0) {
                      operationLogs.unshift(`[${logTime}] [${jobTitle}] Failed to delete ${failed} resources`);
                    }
                  }
                }
              }
            }
          }
        } else {
          operationLogs.unshift(
            `[${logTime}] [${jobTitle}] ❌ Operation failed after ${formatDuration(newLog.duration)}`,
          );
          if (newLog.error) {
            operationLogs.unshift(`[${logTime}] [${jobTitle}] Error: ${newLog.error}`);
          }
        }

        // Keep only the last 50 action log lines
        if (operationLogs.length > 50) {
          operationLogs.splice(50);
        }
      }

      // (action logs are rebuilt from server data on each load)
    }
  } catch (error) {
    console.error('Failed to load maintenance data:', error);
    // Use defaults if everything fails
    vacuumLogTableConfig.value = {
      id: 0,
      operation: 'vacuumLogTable',
      enabled: false,
      schedule: '0 5 * * *',
      total_runs: 0,
      last_run: '',
      created: 0,
      updated: 0,
    };
  }
};

const loadMoreLogs = async () => {
  if (!hasMoreLogs.value || isLoadingMore.value) return;

  isLoadingMore.value = true;
  try {
    logsLimit.value += 10;
    const moreLogsData = await apiClient.getMaintenanceLogs(logsLimit.value);
    logs.value = moreLogsData || [];
    hasMoreLogs.value = (moreLogsData || []).length === logsLimit.value;

    // Force scroll container to recognize new content height
    await nextTick();
  } catch (error) {
    console.error('Failed to load more logs:', error);
  } finally {
    isLoadingMore.value = false;
  }
};

const addActionLog = (message: string, jobType: ActionType = 'vacuum') => {
  const now = toLocaleString(new Date());
  const jobTitle = actionTitles.value[jobType];
  const operationLogs = actionLogsByType.value[jobType];
  operationLogs.unshift(`[${now}] [${jobTitle}] ${message}`);
  // Keep only the last 50 lines for this action.
  operationLogs.splice(50);
};

const saveStaleAgentConfig = async (silent = false) => {
  if (!canWrite.value) return;
  isSavingStaleAgent.value = true;
  if (!silent) {
    addActionLog('Saving stale agent cleanup configuration...', 'stale_agent');
  }

  try {
    // Track what's changing
    const originalEnabled = staleAgentCleanupConfig.value.enabled;
    const originalSchedule = staleAgentCleanupConfig.value.schedule;

    const updatedConfig = await apiClient.updateMaintenanceConfigByAction(
      'stale_agent_cleanup',
      {
        enabled: staleAgentCleanupConfig.value.enabled,
        schedule: staleAgentCleanupConfig.value.schedule,
      },
      { silent: true },
    );

    // Update local config with server response
    staleAgentCleanupConfig.value.enabled = updatedConfig.enabled;
    staleAgentCleanupConfig.value.schedule = updatedConfig.schedule;
    staleAgentCleanupConfig.value.id = updatedConfig.id;
    staleAgentCleanupConfig.value.created = updatedConfig.created;
    staleAgentCleanupConfig.value.updated = updatedConfig.updated;

    const changes = [];
    if (originalEnabled !== updatedConfig.enabled) {
      changes.push(`enabled: ${originalEnabled} → ${updatedConfig.enabled}`);
    }
    if (originalSchedule !== updatedConfig.schedule) {
      changes.push(`schedule: ${originalSchedule} → ${updatedConfig.schedule}`);
    }

    if (changes.length > 0) {
      if (silent) {
        addActionLog(`${changes.join(', ')}`, 'stale_agent');
      } else {
        addActionLog(`Configuration saved with changes: ${changes.join(', ')}`, 'stale_agent');
      }
    } else if (!silent) {
      addActionLog('Configuration saved (no changes)', 'stale_agent');
    }
  } catch (error) {
    console.error('Failed to save stale agent cleanup configuration:', error);
    const errorMessage = (error as Error).message || 'Unknown error';
    addActionLog(`Error saving configuration: ${errorMessage}`, 'stale_agent');

    reportConfigError('stale_agent', error);
  } finally {
    isSavingStaleAgent.value = false;
  }
};

const saveDockerConfig = async (silent = false) => {
  if (!canWrite.value) return;
  isSavingDocker.value = true;
  if (!silent) {
    addActionLog('Saving Docker cleanup configuration...', 'docker');
  }

  try {
    const updatedConfig = await apiClient.updateMaintenanceConfigByAction(
      'docker_cleanup',
      {
        enabled: dockerCleanupConfig.value.enabled,
        schedule: dockerCleanupConfig.value.schedule,
        stale_threshold: dockerCleanupConfig.value.stale_threshold || 3600,
      },
      { silent: true },
    );

    dockerCleanupConfig.value.enabled = updatedConfig.enabled;
    dockerCleanupConfig.value.schedule = updatedConfig.schedule;
    dockerCleanupConfig.value.id = updatedConfig.id;
    dockerCleanupConfig.value.created = updatedConfig.created;
    dockerCleanupConfig.value.updated = updatedConfig.updated;
    dockerCleanupConfig.value.stale_threshold = updatedConfig.stale_threshold || 3600;

    if (!silent) {
      addActionLog('Configuration saved', 'docker');
    }
  } catch (error) {
    console.error('Failed to save Docker cleanup configuration:', error);
    addActionLog(`Error saving configuration: ${(error as Error).message}`, 'docker');
    reportConfigError('docker', error);
  } finally {
    isSavingDocker.value = false;
  }
};

const runDockerCleanup = async () => {
  if (!canWrite.value) return;
  isRunningDockerCleanup.value = true;
  addActionLog('Triggering Docker resource cleanup...', 'docker');

  try {
    await apiClient.runMaintenanceNow('dockerCleanup');
    addActionLog('Docker cleanup triggered on agent, waiting for result...', 'docker');
    announce(t('admin.settings.maintenance.notify_text_docker_cleanup_started'));

    // Poll for results since cleanup can take 10+ seconds
    const previousLogCount = logs.value.length;
    const pollInterval = 5000;
    const maxAttempts = 12; // up to 60s
    let attempts = 0;
    const poll = async () => {
      attempts++;
      await loadData();
      if (logs.value.length > previousLogCount || attempts >= maxAttempts) {
        isRunningDockerCleanup.value = false;
      } else {
        setTimeout(() => void poll(), pollInterval);
      }
    };
    setTimeout(() => void poll(), pollInterval);
  } catch (error) {
    console.error('Failed to trigger Docker cleanup:', error);
    addActionLog(`Error: ${(error as Error).message}`, 'docker');
    notifications.notify({
      title: t('admin.settings.maintenance.notify_text_docker_cleanup_error'),
      type: 'error',
    });
    isRunningDockerCleanup.value = false;
  }
};

const saveK8sConfig = async (silent = false) => {
  if (!canWrite.value) return;
  isSavingK8s.value = true;
  if (!silent) {
    addActionLog('Saving Kubernetes cleanup configuration...', 'kubernetes');
  }

  try {
    // Track what's changing
    const originalEnabled = kubernetesCleanupConfig.value.enabled;
    const originalSchedule = kubernetesCleanupConfig.value.schedule;
    const originalDryRun = k8sCleanupDryRun.value;

    const updatedConfig = await apiClient.updateMaintenanceConfigByAction(
      'kubernetes_cleanup',
      {
        enabled: kubernetesCleanupConfig.value.enabled,
        schedule: kubernetesCleanupConfig.value.schedule,
        dry_run: k8sCleanupDryRun.value,
      },
      { silent: true },
    );

    // Update local config with server response
    kubernetesCleanupConfig.value.enabled = updatedConfig.enabled;
    kubernetesCleanupConfig.value.schedule = updatedConfig.schedule;
    kubernetesCleanupConfig.value.id = updatedConfig.id;
    kubernetesCleanupConfig.value.created = updatedConfig.created;
    kubernetesCleanupConfig.value.updated = updatedConfig.updated;
    k8sCleanupDryRun.value = updatedConfig.dry_run || false;

    config.value.kubernetes_cleanup_available = updatedConfig.kubernetes_cleanup_available || false;

    const changes = [];
    if (originalEnabled !== updatedConfig.enabled) {
      changes.push(`enabled: ${originalEnabled} → ${updatedConfig.enabled}`);
    }
    if (originalSchedule !== updatedConfig.schedule) {
      changes.push(`schedule: ${originalSchedule} → ${updatedConfig.schedule}`);
    }
    if (originalDryRun !== updatedConfig.dry_run) {
      changes.push(`dry_run: ${originalDryRun} → ${updatedConfig.dry_run}`);
    }

    if (changes.length > 0) {
      if (silent) {
        addActionLog(`${changes.join(', ')}`, 'kubernetes');
      } else {
        addActionLog(`Configuration saved with changes: ${changes.join(', ')}`, 'kubernetes');
      }
    } else if (!silent) {
      addActionLog('Configuration saved (no changes)', 'kubernetes');
    }
  } catch (error) {
    console.error('Failed to save Kubernetes cleanup configuration:', error);
    const errorMessage = (error as Error).message || 'Unknown error';
    addActionLog(`Error saving configuration: ${errorMessage}`, 'kubernetes');

    reportConfigError('kubernetes', error);
  } finally {
    isSavingK8s.value = false;
  }
};

const saveConfig = async (silent = false) => {
  if (!canWrite.value) return;
  isSaving.value = true;
  if (!silent) {
    addActionLog('Saving vacuum maintenance configuration...');
  }

  try {
    // Track what's changing
    const originalEnabled = vacuumLogTableConfig.value.enabled;
    const originalSchedule = vacuumLogTableConfig.value.schedule;

    // Save vacuum-specific config
    const updatedConfig = await apiClient.updateMaintenanceConfigByAction(
      'vacuum',
      {
        enabled: vacuumLogTableConfig.value.enabled,
        schedule: vacuumLogTableConfig.value.schedule,
      },
      { silent: true },
    );

    // Update local config with server response
    vacuumLogTableConfig.value.enabled = updatedConfig.enabled;
    vacuumLogTableConfig.value.schedule = updatedConfig.schedule;
    vacuumLogTableConfig.value.id = updatedConfig.id;
    vacuumLogTableConfig.value.created = updatedConfig.created;
    vacuumLogTableConfig.value.updated = updatedConfig.updated;

    // Show specific changes
    const changes = [];
    if (originalEnabled !== updatedConfig.enabled) {
      changes.push(`enabled: ${originalEnabled} → ${updatedConfig.enabled}`);
    }
    if (originalSchedule !== updatedConfig.schedule) {
      changes.push(`schedule: ${originalSchedule} → ${updatedConfig.schedule}`);
    }

    if (changes.length > 0) {
      if (silent) {
        addActionLog(`${changes.join(', ')}`);
      } else {
        addActionLog(`Configuration saved with changes: ${changes.join(', ')}`);
      }
    } else if (!silent) {
      addActionLog('Configuration saved (no changes)');
    }
  } catch (error) {
    console.error('Failed to save vacuum maintenance configuration:', error);
    const errorMessage = (error as Error).message || 'Unknown error';
    addActionLog(`Error saving configuration: ${errorMessage}`);
    reportConfigError('vacuum', error);
  } finally {
    isSaving.value = false;
  }
};

const runNow = async () => {
  if (!canWrite.value) return;
  isRunning.value = true;

  // Add divider if there are existing logs
  if (actionLogsByType.value.vacuum.length > 0) {
    addActionLog('─'.repeat(50));
  }

  addActionLog('Starting log vacuum maintenance operation...');

  try {
    // const _logCountBefore = logs.value.length;
    const startTime = Date.now();

    // Get initial stats for comparison
    // const _initialStats = stats.value;

    await apiClient.runMaintenanceNow('vacuumLogTable');

    announce(t('admin.settings.maintenance.notify_text_run_started'));

    // Poll for completion with exponential backoff
    let pollCount = 0;
    const maxPolls = 5; // Try up to 5 times
    const pollDelays = [2000, 3000, 5000, 8000, 10000]; // Wait 2s, 3s, 5s, 8s, 10s

    const checkForCompletion = async () => {
      await loadData(true);

      // Check if we have any logs and if the latest one is from after we started
      if (logs.value.length > 0) {
        const latestLog = logs.value[0];
        const latestLogTime = new Date(latestLog.run_time).getTime();

        // Check if this log is from our current operation (with 2 second tolerance for clock differences)
        if (latestLogTime >= startTime - 2000) {
          const duration = latestLog.duration;
          const success = latestLog.success;
          const details = latestLog.details;

          // Log the actual details we received for debugging
          // console.log('Maintenance log details:', details);

          if (success) {
            if (details) {
              // Parse operation details
              const operations = [];
              if (details.includes('VACUUM')) {
                operations.push('VACUUM');
              }
              if (details.includes('OPTIMIZE')) {
                operations.push('OPTIMIZE');
              }
              if (details.includes('ANALYZE')) {
                operations.push('ANALYZE');
              }

              addActionLog(`✅ Operation completed in ${formatDuration(duration)}`);
              addActionLog(`Operations performed: ${operations.join(', ')}`);

              // Check if size information is available in details
              const beforeMatch = details.match(SIZE_BEFORE_REGEX);
              const afterMatch = details.match(SIZE_AFTER_REGEX);
              const savedMatch = details.match(SIZE_SAVED_REGEX);

              if (beforeMatch && afterMatch) {
                addActionLog(`Table size before: ${beforeMatch[1]} MB`);
                addActionLog(`Table size after: ${afterMatch[1]} MB`);
                if (savedMatch && Number.parseFloat(savedMatch[1]) > 0) {
                  addActionLog(`Space reclaimed: ${savedMatch[1]} MB`);
                } else {
                  addActionLog(`Space reclaimed: 0.00 MB`);
                }
              } else {
                // No size information available
                addActionLog(`Note: Database size statistics were not captured for this operation`);
              }
            } else {
              addActionLog(`✅ Operation completed in ${formatDuration(duration)}`);
            }
          } else {
            addActionLog(`❌ Operation failed after ${formatDuration(duration)}`);
            if (latestLog.error) {
              addActionLog(`Error: ${latestLog.error}`);
            }
          }

          isRunning.value = false;
          return; // Exit after processing the log
        }
      }

      // No new log entry found yet, try again if we haven't exceeded max polls
      pollCount++;
      if (pollCount < maxPolls) {
        addActionLog(`Still running... checking again in ${pollDelays[pollCount] / 1000}s`);
        setTimeout(checkForCompletion, pollDelays[pollCount]);
        return; // Don't set isRunning to false yet
      } else {
        // Exceeded max polls, show generic completion message
        const totalDuration = Date.now() - startTime;
        addActionLog(`Operation completed (${formatDuration(totalDuration)} total)`);

        // Do one final data reload to ensure we have the latest logs
        setTimeout(loadData, 2000, true);
      }

      isRunning.value = false;
    };

    // Start polling after initial delay
    setTimeout(checkForCompletion, pollDelays[0]);
  } catch (error) {
    const errorMessage = (error as Error).message || 'Unknown error';
    addActionLog(`❌ Error starting operation: ${errorMessage}`);
    notifications.notify({
      title: t('admin.settings.maintenance.notify_text_run_error'),
      type: 'error',
    });
    isRunning.value = false;
  }
};

const runStaleAgentCleanup = async () => {
  if (!canWrite.value) return;
  isRunningStaleAgentCleanup.value = true;

  // Add divider if there are existing logs
  if (actionLogsByType.value.stale_agent.length > 0) {
    addActionLog('─'.repeat(50), 'stale_agent');
  }

  addActionLog('Starting stale agent cleanup...', 'stale_agent');

  try {
    const startTime = Date.now();

    await apiClient.runMaintenanceNow('staleAgentCleanup');

    announce(t('admin.settings.maintenance.notify_text_stale_agent_cleanup_started'));

    // Poll for completion with exponential backoff
    let pollCount = 0;
    const maxPolls = 5; // Try up to 5 times
    const pollDelays = [2000, 3000, 5000, 8000, 10000]; // Wait 2s, 3s, 5s, 8s, 10s

    const checkForCompletion = async () => {
      await loadData(true);

      // Check if we have any logs and if the latest one is from after we started
      if (logs.value.length > 0) {
        const latestLog = logs.value[0];
        const latestLogTime = new Date(latestLog.run_time).getTime();

        // Check if this log is from our current operation (with 2 second tolerance for clock differences)
        if (
          latestLogTime >= startTime - 2000 &&
          latestLog.details &&
          latestLog.details.includes('Stale agent cleanup')
        ) {
          const duration = latestLog.duration;
          const success = latestLog.success;

          if (success) {
            addActionLog(`✅ Stale agent cleanup completed in ${formatDuration(duration)}`, 'stale_agent');

            // Parse details for stale agents found/deleted
            const details = latestLog.details;
            const totalAgentsMatch = details.match(TOTAL_AGENTS_REGEX);
            const staleFoundMatch = details.match(STALE_FOUND_REGEX);
            const deletedMatch = details.match(DELETED_REGEX);

            if (totalAgentsMatch) {
              const totalAgents = Number.parseInt(totalAgentsMatch[1]);
              const staleFound = staleFoundMatch ? Number.parseInt(staleFoundMatch[1]) : 0;
              const deleted = deletedMatch ? Number.parseInt(deletedMatch[1]) : 0;

              addActionLog(`Total agents: ${totalAgents}`, 'stale_agent');

              if (staleFound === 0) {
                addActionLog('No stale agents found - all agents are active!', 'stale_agent');
              } else {
                addActionLog(`Found ${staleFound} stale agents`, 'stale_agent');
                if (deleted > 0) {
                  addActionLog(`Successfully deleted ${deleted} stale agents`, 'stale_agent');
                }
                if (staleFound > deleted) {
                  addActionLog(`Failed to delete ${staleFound - deleted} agents`, 'stale_agent');
                }
              }
            } else if (staleFoundMatch) {
              // Fallback if total agents not in details
              const staleFound = Number.parseInt(staleFoundMatch[1]);
              const deleted = deletedMatch ? Number.parseInt(deletedMatch[1]) : 0;

              if (staleFound === 0) {
                addActionLog('No stale agents found', 'stale_agent');
              } else {
                addActionLog(`Found ${staleFound} stale agents`, 'stale_agent');
                if (deleted > 0) {
                  addActionLog(`Successfully deleted ${deleted} agents`, 'stale_agent');
                }
                if (staleFound > deleted) {
                  addActionLog(`Failed to delete ${staleFound - deleted} agents`, 'stale_agent');
                }
              }
            }
          } else {
            addActionLog(`❌ Stale agent cleanup failed after ${formatDuration(duration)}`, 'stale_agent');
            if (latestLog.error) {
              addActionLog(`Error: ${latestLog.error}`, 'stale_agent');
            }
          }

          isRunningStaleAgentCleanup.value = false;
          return; // Exit after processing the log
        }
      }

      // No new log entry found yet, try again if we haven't exceeded max polls
      pollCount++;
      if (pollCount < maxPolls) {
        addActionLog(`Still running... checking again in ${pollDelays[pollCount] / 1000}s`, 'stale_agent');
        setTimeout(checkForCompletion, pollDelays[pollCount]);
        return; // Don't set isRunning to false yet
      } else {
        // Exceeded max polls, show generic completion message
        const totalDuration = Date.now() - startTime;
        addActionLog(`Operation completed (${formatDuration(totalDuration)} total)`, 'stale_agent');

        // Do one final data reload to ensure we have the latest logs
        setTimeout(loadData, 2000, true);
      }

      isRunningStaleAgentCleanup.value = false;
    };

    // Start polling after initial delay
    setTimeout(checkForCompletion, pollDelays[0]);
  } catch (error) {
    const errorMessage = (error as Error).message || 'Unknown error';
    addActionLog(`❌ Error starting stale agent cleanup: ${errorMessage}`, 'stale_agent');
    notifications.notify({
      title: t('admin.settings.maintenance.notify_text_stale_agent_cleanup_error'),
      type: 'error',
    });
    isRunningStaleAgentCleanup.value = false;
  }
};

const runK8sCleanup = async () => {
  if (!canWrite.value) return;
  isRunningK8sCleanup.value = true;

  // Add divider if there are existing logs
  if (actionLogsByType.value.kubernetes.length > 0) {
    addActionLog('─'.repeat(50), 'kubernetes');
  }

  addActionLog(`Starting Kubernetes resource cleanup${k8sCleanupDryRun.value ? ' (dry run)' : ''}...`, 'kubernetes');

  try {
    const startTime = Date.now();

    await apiClient.runMaintenanceNow('kubernetesCleanup', k8sCleanupDryRun.value);

    announce(t('admin.settings.maintenance.notify_text_k8s_cleanup_started'));

    // Poll for completion with exponential backoff
    let pollCount = 0;
    const maxPolls = 5; // Try up to 5 times
    const pollDelays = [2000, 3000, 5000, 8000, 10000]; // Wait 2s, 3s, 5s, 8s, 10s

    const checkForCompletion = async () => {
      await loadData(true);

      // Check if we have any logs and if the latest one is from after we started
      if (logs.value.length > 0) {
        const latestLog = logs.value[0];
        const latestLogTime = new Date(latestLog.run_time).getTime();

        // Check if this log is from our current operation (with 2 second tolerance for clock differences)
        if (
          latestLogTime >= startTime - 2000 &&
          latestLog.details &&
          latestLog.details.includes('Kubernetes resource cleanup')
        ) {
          const duration = latestLog.duration;
          const success = latestLog.success;

          if (success) {
            addActionLog(`✅ Kubernetes cleanup completed in ${formatDuration(duration)}`, 'kubernetes');
          } else {
            addActionLog(`❌ Kubernetes cleanup failed after ${formatDuration(duration)}`, 'kubernetes');
            if (latestLog.error) {
              addActionLog(`Error: ${latestLog.error}`, 'kubernetes');
            }
          }

          isRunningK8sCleanup.value = false;
          return; // Exit after processing the log
        }
      }

      // No new log entry found yet, try again if we haven't exceeded max polls
      pollCount++;
      if (pollCount < maxPolls) {
        addActionLog(`Still running... checking again in ${pollDelays[pollCount] / 1000}s`, 'kubernetes');
        setTimeout(checkForCompletion, pollDelays[pollCount]);
        return; // Don't set isRunning to false yet
      } else {
        // Exceeded max polls, show generic completion message
        const totalDuration = Date.now() - startTime;
        addActionLog(`Operation completed (${formatDuration(totalDuration)} total)`, 'kubernetes');

        // Do one final data reload to ensure we have the latest logs
        setTimeout(loadData, 2000, true);
      }

      isRunningK8sCleanup.value = false;
    };

    // Start polling after initial delay
    setTimeout(checkForCompletion, pollDelays[0]);
  } catch (error) {
    const errorMessage = (error as Error).message || 'Unknown error';
    addActionLog(`❌ Error starting Kubernetes cleanup: ${errorMessage}`, 'kubernetes');
    notifications.notify({
      title: t('admin.settings.maintenance.notify_text_k8s_cleanup_error'),
      type: 'error',
    });
    isRunningK8sCleanup.value = false;
  }
};

const saveOrphanedDataConfig = async (silent = false) => {
  if (!canWrite.value) return;
  isSavingOrphanedData.value = true;
  if (!silent) {
    addActionLog('Saving orphaned data cleanup configuration...', 'orphaned_data');
  }

  try {
    const updatedConfig = await apiClient.updateMaintenanceConfigByAction(
      'orphaned_data_cleanup',
      {
        enabled: orphanedDataCleanupConfig.value.enabled,
        schedule: orphanedDataCleanupConfig.value.schedule,
      },
      { silent: true },
    );

    orphanedDataCleanupConfig.value.enabled = updatedConfig.enabled;
    orphanedDataCleanupConfig.value.schedule = updatedConfig.schedule;
    orphanedDataCleanupConfig.value.id = updatedConfig.id;
    orphanedDataCleanupConfig.value.created = updatedConfig.created;
    orphanedDataCleanupConfig.value.updated = updatedConfig.updated;
  } catch (error) {
    console.error('Failed to save orphaned data cleanup configuration:', error);
    const errorMessage = (error as Error).message || 'Unknown error';
    addActionLog(`Error saving configuration: ${errorMessage}`, 'orphaned_data');
    reportConfigError('orphaned_data', error);
  } finally {
    isSavingOrphanedData.value = false;
  }
};

const runOrphanedDataCleanup = async () => {
  if (!canWrite.value) return;
  isRunningOrphanedData.value = true;
  addActionLog(`Starting orphaned data cleanup${orphanedDataDryRun.value ? ' (dry run)' : ''}...`, 'orphaned_data');

  try {
    await apiClient.runMaintenanceNow('orphanedDataCleanup', orphanedDataDryRun.value);
    notifications.notify({
      title: t('admin.settings.maintenance.notify_text_orphaned_data_cleanup_started'),
      type: 'success',
    });
  } catch (error) {
    console.error('Failed to run orphaned data cleanup:', error);
    notifications.notify({
      title: t('admin.settings.maintenance.notify_text_orphaned_data_cleanup_error'),
      type: 'error',
    });
  } finally {
    isRunningOrphanedData.value = false;
  }
};

const formatDate = (dateString: string) => toLocaleString(new Date(dateString));

const isSavingConfigs = computed(
  () =>
    isSaving.value ||
    isSavingK8s.value ||
    isSavingStaleAgent.value ||
    isSavingDocker.value ||
    isSavingOrphanedData.value,
);

async function saveConfigs() {
  const savers: Record<string, (silent?: boolean) => Promise<void>> = {
    vacuum: saveConfig,
    kubernetes: saveK8sConfig,
    stale_agent: saveStaleAgentConfig,
    docker: saveDockerConfig,
    orphaned_data: saveOrphanedDataConfig,
  };
  configSaveError.value = '';
  await Promise.all(
    Object.keys(savers)
      .filter(isConfigDirty)
      .map((key) => savers[key]()),
  );
  // Reloading moves the saved baseline, so only a failed save stays dirty.
  await loadData();
  if (!hasDirtyConfig.value) savedCount.value += 1;
}

function discardEdits() {
  configSaveError.value = '';
  const configs = currentConfigs();
  for (const [key, saved] of Object.entries(savedConfigs.value)) {
    const [enabled, schedule, staleThreshold] = JSON.parse(saved) as [boolean, string, number | undefined];
    Object.assign(configs[key], { enabled, schedule, stale_threshold: staleThreshold });
  }
  k8sCleanupDryRun.value = savedK8sDryRun.value;
}

interface MaintenanceJob {
  action: ActionType;
  description: string;
  removesData: boolean;
  dryRun?: Ref<boolean>;
  run: () => Promise<void>;
}

const jobToConfirm = ref<ActionType>();

const jobs = computed(() => {
  const job = <C extends MaintenanceOperationConfig>(
    action: ActionType,
    config: C,
    rest: { description: string; running: boolean; runTitle: string; envManaged?: boolean; needsEnabled?: boolean },
  ) => ({ action, config, lastRun: formatLastRun(config.last_run || ''), ...rest });

  return [
    job('vacuum', vacuumLogTableConfig.value, {
      description: t('admin.settings.maintenance.operations.vacuum_log_table_desc'),
      running: isRunning.value,
      runTitle: t('admin.settings.maintenance.run_now'),
      envManaged: vacuumEnvVarsSet.value,
    }),
    job('stale_agent', staleAgentCleanupConfig.value, {
      description: t('admin.settings.maintenance.operations.stale_agent_cleanup_desc'),
      running: isRunningStaleAgentCleanup.value,
      runTitle: t('admin.settings.maintenance.run_stale_agent_cleanup'),
      envManaged: staleAgentEnvVarsSet.value,
    }),
    ...(config.value.kubernetes_cleanup_available
      ? [
          {
            ...job('kubernetes', kubernetesCleanupConfig.value, {
              description: t('admin.settings.maintenance.operations.kubernetes_cleanup_desc'),
              running: isRunningK8sCleanup.value,
              runTitle: kubernetesCleanupConfig.value.enabled
                ? t('admin.settings.maintenance.run_kubernetes_cleanup')
                : t('admin.settings.maintenance.k8s_cleanup_disabled'),
              envManaged: kubernetesEnvVarsSet.value,
              needsEnabled: true,
            }),
            lastRun: formatLastK8sCleanup(),
          },
        ]
      : []),
    ...(dockerCleanupAvailable.value
      ? [
          job('docker', dockerCleanupConfig.value, {
            description: t('admin.settings.maintenance.operations.docker_cleanup_desc'),
            running: isRunningDockerCleanup.value,
            runTitle: t('admin.settings.maintenance.run_docker_cleanup'),
            needsEnabled: true,
          }),
        ]
      : []),
    job('orphaned_data', orphanedDataCleanupConfig.value, {
      description: t('admin.settings.maintenance.operations.orphaned_data_cleanup_desc'),
      running: isRunningOrphanedData.value,
      runTitle: t('admin.settings.maintenance.run_orphaned_data_cleanup'),
      envManaged: orphanedDataEnvVarsSet.value,
      needsEnabled: true,
    }),
  ];
});

const confirmedJob = computed<MaintenanceJob | undefined>(() => {
  const jobs: Record<ActionType, Omit<MaintenanceJob, 'action'>> = {
    vacuum: { description: t('admin.settings.maintenance.confirm.vacuum'), removesData: false, run: runNow },
    stale_agent: {
      description: t('admin.settings.maintenance.confirm.stale_agent'),
      removesData: true,
      run: runStaleAgentCleanup,
    },
    kubernetes: {
      description: t('admin.settings.maintenance.confirm.kubernetes'),
      removesData: true,
      dryRun: k8sCleanupDryRun,
      run: runK8sCleanup,
    },
    docker: {
      description: t('admin.settings.maintenance.confirm.docker'),
      removesData: true,
      run: runDockerCleanup,
    },
    orphaned_data: {
      description: t('admin.settings.maintenance.confirm.orphaned_data'),
      removesData: true,
      dryRun: orphanedDataDryRun,
      run: runOrphanedDataCleanup,
    },
  };
  const action = jobToConfirm.value;
  if (action === undefined) return undefined;
  return { ...jobs[action], action };
});

function setConfirmedDryRun(dryRun: boolean) {
  if (confirmedJob.value?.dryRun) confirmedJob.value.dryRun.value = dryRun;
}

onMounted(() => {
  loadData(true);

  // Poll for new scheduled executions every 30 seconds
  const pollInterval = setInterval(() => {
    loadData();
  }, 30000);

  // Clean up interval when component is unmounted
  onUnmounted(() => {
    clearInterval(pollInterval);
  });
});

useCrowTitle(computed(() => [t('admin.settings.maintenance.maintenance'), t('admin.settings.settings')]));
</script>
