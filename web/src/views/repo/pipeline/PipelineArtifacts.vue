<template>
  <Panel>
    <div v-if="isLoading && !artifacts" class="flex items-center justify-center py-10" aria-live="polite">
      <Spinner class="text-primary" />
      <span class="ml-3 text-sm text-muted-foreground">{{ $t('loading') }}</span>
    </div>

    <p v-else-if="artifacts && !artifacts.enabled" class="py-10 text-center text-muted-foreground">
      {{ $t('repo.pipeline.artifacts.disabled') }}
    </p>

    <p
      v-else-if="artifacts && artifacts.entries.length === 0"
      class="py-10 text-center text-muted-foreground"
      data-testid="artifacts-empty"
    >
      {{ $t('repo.pipeline.artifacts.none') }}
    </p>

    <div v-else-if="artifacts" class="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{{ $t('repo.pipeline.artifacts.name') }}</TableHead>
            <TableHead>{{ $t('repo.pipeline.artifacts.workflow') }}</TableHead>
            <TableHead class="text-right">{{ $t('repo.pipeline.artifacts.size') }}</TableHead>
            <TableHead>{{ $t('repo.pipeline.artifacts.expires') }}</TableHead>
            <TableHead class="w-24" />
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="entry in artifacts.entries" :key="entry.id" data-testid="artifact-entry">
            <TableCell>
              <span class="font-mono text-sm" :title="entry.sha256">{{ entry.name }}</span>
            </TableCell>
            <TableCell>{{ workflowName(entry) }}</TableCell>
            <TableCell class="text-right whitespace-nowrap">{{ formatCacheSize(entry.size) }}</TableCell>
            <TableCell class="whitespace-nowrap" :title="toLocaleString(new Date(entry.expires * 1000))">
              {{ timeAgo(entry.expires * 1000) }}
            </TableCell>
            <TableCell class="text-right whitespace-nowrap">
              <Button variant="ghost" size="icon" as-child>
                <a
                  :href="downloadUrl(entry)"
                  :title="$t('repo.pipeline.artifacts.download')"
                  :aria-label="$t('repo.pipeline.artifacts.download')"
                  data-testid="artifact-download"
                >
                  <Icon name="download" class="h-4 w-4" />
                </a>
              </Button>
              <AlertDialog v-if="repoPermissions.admin">
                <AlertDialogTrigger as-child>
                  <Button
                    variant="ghost"
                    size="icon"
                    :title="$t('repo.pipeline.artifacts.delete')"
                    :disabled="isDeleting"
                    data-testid="artifact-delete"
                  >
                    <Icon name="trash" class="h-4 w-4 text-destructive" />
                  </Button>
                </AlertDialogTrigger>
                <AlertDialogContent>
                  <AlertDialogHeader>
                    <AlertDialogTitle>{{ $t('repo.pipeline.artifacts.delete') }}</AlertDialogTitle>
                    <AlertDialogDescription>
                      {{ $t('repo.pipeline.artifacts.delete_confirm', { name: entry.name }) }}
                    </AlertDialogDescription>
                  </AlertDialogHeader>
                  <AlertDialogFooter>
                    <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
                    <AlertDialogAction @click="deleteArtifact(entry)">{{ $t('delete') }}</AlertDialogAction>
                  </AlertDialogFooter>
                </AlertDialogContent>
              </AlertDialog>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>
  </Panel>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import Panel from '~/components/layout/Panel.vue';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '~/components/ui/alert-dialog';
import { Button } from '~/components/ui/button';
import { Spinner } from '~/components/ui/spinner';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '~/components/ui/table';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useConfig from '~/compositions/useConfig';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useDate } from '~/compositions/useDate';
import { requiredInject } from '~/compositions/useInjectProvide';
import { announce } from '~/lib/announce';
import type { Artifact, RepoArtifacts } from '~/lib/api/types';
import { formatCacheSize } from '~/lib/build-cache';

const repo = requiredInject('repo');
const repoPermissions = requiredInject('repo-permissions');
const pipeline = requiredInject('pipeline');

const apiClient = useApiClient();
const config = useConfig();
const i18n = useI18n();
const { timeAgo, toLocaleString } = useDate();

const artifacts = ref<RepoArtifacts>();

useCrowTitle(
  computed(() => [
    i18n.t('repo.pipeline.artifacts.title'),
    i18n.t('repo.pipeline.pipeline', { pipelineId: pipeline.value.number }),
    repo.value.full_name,
  ]),
);

function workflowName(entry: Artifact): string {
  return pipeline.value.workflows?.find((workflow) => workflow.id === entry.workflow_id)?.name ?? '';
}

function downloadUrl(entry: Artifact): string {
  return `${config.rootPath ?? ''}/api/v1/repos/${repo.value.id}/artifacts/${entry.id}/download`;
}

const { doSubmit: loadArtifacts, isLoading } = useAsyncAction(async () => {
  const result = await apiClient.getPipelineArtifacts(repo.value.id, pipeline.value.id);
  artifacts.value = { ...result, entries: result.entries ?? [] };
});

const { doSubmit: deleteArtifact, isLoading: isDeleting } = useAsyncAction(async (entry: Artifact) => {
  await apiClient.deleteRepoArtifact(repo.value.id, entry.id);
  announce(i18n.t('repo.pipeline.artifacts.notify_text_deleted'));
  await loadArtifacts();
});

onMounted(loadArtifacts);
</script>
