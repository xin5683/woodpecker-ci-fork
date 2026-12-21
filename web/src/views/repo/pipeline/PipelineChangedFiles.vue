<template>
  <PageState
    :empty="files.length === 0"
    :error="shownDiffError"
    :error-title="$t('repo.pipeline.diff_load_failed')"
    :loading="diffLoading"
    @retry="reloadDiff"
  >
    <template #skeleton>
      <span />
    </template>
    <template #empty>
      <EmptyState
        icon="file-edit-outline"
        :title="$t('repo.pipeline.no_changed_files')"
        :description="$t('repo.pipeline.no_changed_files_desc')"
      />
    </template>
    <Panel>
      <p
        v-if="failedStep && failingLines.size > 0"
        class="pb-2 text-sm text-foreground"
        data-testid="failing-log-summary"
      >
        {{
          $t(
            'repo.pipeline.in_failing_log_summary',
            { count: failingLines.size, step: failedStep.name },
            failingLines.size,
          )
        }}
      </p>
      <div class="w-full divide-y divide-border overflow-hidden rounded-md border border-border bg-background">
        <section v-for="folder in folders" :key="folder.path">
          <div
            class="flex items-center gap-2 bg-muted/50 px-3 py-1 text-xs text-muted-foreground"
            :title="folder.path"
            data-testid="changed-folder"
          >
            <Icon name="folder" class="size-3.5 shrink-0" />
            <span class="min-w-0 truncate font-mono">{{ folder.path || $t('repo.pipeline.root_folder') }}</span>
            <span class="ml-auto shrink-0 tabular-nums">{{ folder.files.length }}</span>
          </div>
          <ul class="divide-y divide-border/60">
            <li v-for="file in folder.files" :key="file.path">
              <div
                v-if="!file.lines.length && !diffLoading"
                class="flex min-h-8 items-center gap-2 pr-3 text-sm"
                :class="pipeline.forge_url ? 'hover:bg-accent' : ''"
              >
                <component
                  :is="pipeline.forge_url ? 'a' : 'div'"
                  :href="pipeline.forge_url || undefined"
                  :target="pipeline.forge_url ? '_blank' : undefined"
                  :rel="pipeline.forge_url ? 'noopener noreferrer' : undefined"
                  class="flex min-w-0 flex-1 items-center gap-2 py-1 pl-3"
                  :class="pipeline.forge_url ? 'focus-visible:outline-2 focus-visible:outline-ring' : ''"
                  :title="pipeline.forge_url ? `${$t('repo.pipeline.open_file_in_forge')}: ${file.path}` : file.path"
                  data-testid="changed-file-plain"
                >
                  <Icon name="file" class="size-4 shrink-0 text-muted-foreground" />
                  <span class="min-w-0 truncate font-mono">{{ file.name }}</span>
                  <Icon
                    v-if="pipeline.forge_url"
                    name="ph:arrow-square-out"
                    class="size-3.5 shrink-0 text-muted-foreground"
                  />
                </component>
                <PipelineFileLogMarker
                  v-if="failedStep && file.failingLine"
                  :step="failedStep"
                  :line="file.failingLine"
                />
              </div>
              <details v-else class="group">
                <summary
                  class="flex min-h-8 cursor-pointer list-none items-center gap-2 px-3 py-1 text-sm hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring [&::-webkit-details-marker]:hidden"
                >
                  <Icon
                    name="chevron-right"
                    class="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-90"
                  />
                  <span class="min-w-0 truncate font-mono" :title="file.path">{{ file.name }}</span>
                  <Badge v-if="file.status" variant="outline" class="shrink-0" data-testid="file-status">
                    {{ statusLabels[file.status] }}
                  </Badge>
                  <PipelineFileLogMarker
                    v-if="failedStep && file.failingLine"
                    :step="failedStep"
                    :line="file.failingLine"
                  />
                  <span v-if="file.additions || file.deletions" class="ml-auto flex shrink-0 gap-2 font-mono text-xs">
                    <span class="flex items-center text-green-700 dark:text-green-400">
                      <Icon name="plus" class="h-3 w-3" />{{ file.additions }}
                    </span>
                    <span class="flex items-center text-red-700 dark:text-red-400">
                      <Icon name="status-skipped" class="h-3 w-3" />{{ file.deletions }}
                    </span>
                  </span>
                </summary>

                <div v-if="file.lines.length" class="overflow-x-auto border-t border-border bg-muted/20">
                  <pre class="min-w-max py-2 font-mono text-xs leading-5"><code><span
                    v-for="(line, index) in file.lines"
                    :key="index"
                    class="block min-h-5 whitespace-pre px-3"
                    :class="lineClass(line.type)"
                  >{{ line.content || ' ' }}</span></code></pre>
                </div>
                <p v-else class="border-t border-border px-4 py-3 text-sm text-muted-foreground">
                  {{ $t('repo.pipeline.diff_loading') }}
                </p>
              </details>
            </li>
          </ul>
        </section>
      </div>
      <p v-if="diffUnavailable" class="pt-2 text-xs text-muted-foreground" data-testid="diff-not-available">
        {{ $t('repo.pipeline.diff_not_available') }}
      </p>
    </Panel>
  </PageState>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import PageState from '~/components/layout/PageState.vue';
import Panel from '~/components/layout/Panel.vue';
import { findFilesInLog } from '~/components/repo/pipeline/changed-files-in-log';
import { findFirstFailedStep } from '~/components/repo/pipeline/failed-step';
import PipelineFileLogMarker from '~/components/repo/pipeline/PipelineFileLogMarker.vue';
import { readStepLogs } from '~/components/repo/pipeline/useFailureLine';
import { Badge } from '~/components/ui/badge';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncData } from '~/compositions/useAsyncData';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { requiredInject } from '~/compositions/useInjectProvide';
import { ApiRequestError } from '~/lib/api/client';
import { diffFileStatus, parseUnifiedDiff } from '~/lib/unified-diff';
import type { DiffFileStatus, DiffLine } from '~/lib/unified-diff';
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

const repo = requiredInject('repo');
const pipeline = requiredInject('pipeline');
const apiClient = useApiClient();

const {
  data: diffResponse,
  loading: diffLoading,
  error: diffError,
  reload: reloadDiff,
} = useAsyncData(() => apiClient.getPipelineDiff(repo.value.id, pipeline.value.number));

// 501: the forge has no raw diffs. 401: its token has expired. Retrying changes neither,
// and the changed file names remain useful either way.
const DIFF_UNAVAILABLE_STATUSES = new Set([401, 501]);
const diffUnavailable = computed(
  () => diffError.value instanceof ApiRequestError && DIFF_UNAVAILABLE_STATUSES.has(diffError.value.status),
);
const shownDiffError = computed(() => (diffUnavailable.value ? undefined : diffError.value));

const { t } = useI18n();
useCrowTitle(
  computed(() => [
    t('repo.pipeline.files'),
    t('repo.pipeline.pipeline', { pipelineId: pipeline.value.number }),
    repo.value.full_name,
  ]),
);

const statusLabels = computed<Record<DiffFileStatus, string>>(() => ({
  added: t('repo.pipeline.file_status.added'),
  modified: t('repo.pipeline.file_status.modified'),
  deleted: t('repo.pipeline.file_status.deleted'),
  renamed: t('repo.pipeline.file_status.renamed'),
}));

const failedStep = computed(() => findFirstFailedStep(pipeline.value));
const failingLines = ref(new Map<string, number>());

watch(
  [() => failedStep.value?.id, () => pipeline.value.changed_files],
  async ([stepId, paths]) => {
    failingLines.value = new Map();
    if (stepId === undefined || !paths?.length) return;
    try {
      const logs = await readStepLogs(apiClient, repo.value.id, pipeline.value.number, stepId);
      if (stepId === failedStep.value?.id) {
        failingLines.value = findFilesInLog(paths, logs ?? []);
      }
    } catch {
      // The markers are a hint: the list is complete without them.
    }
  },
  { immediate: true },
);

const files = computed(() => {
  const parsed = parseUnifiedDiff(diffResponse.value?.diff ?? '');
  const byPath = new Map(parsed.map((file) => [file.path, file]));
  return (pipeline.value.changed_files ?? []).map((path) => {
    const file = byPath.get(path);
    const lines = file?.lines ?? [];
    const separator = path.lastIndexOf('/');
    return {
      path,
      folder: path.slice(0, Math.max(separator, 0)),
      name: path.slice(separator + 1),
      failingLine: failingLines.value.get(path),
      lines,
      status: file ? diffFileStatus(lines) : undefined,
      additions: lines.filter((line) => line.type === 'addition').length,
      deletions: lines.filter((line) => line.type === 'deletion').length,
    };
  });
});

const folders = computed(() => {
  const groups = new Map<string, typeof files.value>();
  for (const file of files.value) {
    groups.set(file.folder, [...(groups.get(file.folder) ?? []), file]);
  }
  return [...groups.entries()]
    .map(([path, grouped]) => ({ path, files: grouped }))
    .toSorted((a, b) => a.path.localeCompare(b.path));
});

function lineClass(type: DiffLine['type']): string {
  switch (type) {
    case 'addition':
      return 'bg-green-500/10 text-green-900 dark:text-green-200';
    case 'deletion':
      return 'bg-red-500/10 text-red-900 dark:text-red-200';
    case 'hunk':
      return 'bg-blue-500/10 text-blue-700 dark:text-blue-300';
    case 'metadata':
      return 'text-muted-foreground';
    default:
      return '';
  }
}
</script>
