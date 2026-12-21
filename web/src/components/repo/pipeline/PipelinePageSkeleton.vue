<template>
  <PageSkeleton class="max-md:[&>header]:hidden" enable-tabs full-width-header :fluid-content="showsTasks">
    <template #breadcrumb>
      <PageBreadcrumb v-if="repo" :items="breadcrumb" />
      <span v-else class="flex h-[16px] items-center"><Skeleton class="h-3 w-56 max-w-full" /></span>
    </template>
    <template #title>
      <PipelineStatusIcon v-if="status" :status="status" class="flex shrink-0" size="1.25rem" />
      <Skeleton v-else class="size-5 shrink-0 rounded-full" />
      <span v-if="message" class="min-w-0 truncate">{{ message }}</span>
      <Skeleton v-else class="h-5 w-96 max-w-full" />
    </template>
    <template #headerActions>
      <div class="flex min-w-0 flex-1 items-center gap-2 pl-1 md:justify-end md:pl-0">
        <Skeleton class="h-8 w-16 shrink-0 pointer-coarse:h-[40px]" />
      </div>
    </template>
    <template v-if="isPhone" #toolbar>
      <div
        class="-mx-3 -mt-3 flex h-[44px] items-center gap-1 border-b border-border bg-background pr-3 sm:-mx-4"
        data-testid="pipeline-identity-skeleton"
      >
        <span class="size-[44px] shrink-0" />
        <span class="flex min-w-0 flex-1 flex-col gap-1">
          <span v-if="message" class="truncate text-sm leading-tight font-medium text-foreground">{{ message }}</span>
          <Skeleton v-else class="h-3.5 w-40 max-w-full" />
          <Skeleton class="h-3 w-24 max-w-full" />
        </span>
        <Skeleton class="h-8 w-16 shrink-0" />
        <Skeleton class="h-8 w-20 shrink-0" />
      </div>
    </template>
    <template #tabs><PageTabsSkeleton class="md:flex-1" :widths="[54, 64, 48, 48, 60]" /></template>
    <template #tabActions>
      <div class="hidden gap-3 md:flex md:flex-nowrap md:justify-end" aria-hidden="true">
        <Skeleton class="h-3.5 w-24" />
        <Skeleton class="h-3.5 w-14" />
      </div>
    </template>
    <Container v-if="showsTasks" full-width class="flex min-h-0 flex-1 flex-col overflow-hidden md:px-4">
      <PipelineBodySkeleton />
    </Container>
    <ListSkeleton v-else :header="false" :rows="4" />
  </PageSkeleton>
</template>

<script lang="ts" setup>
import { useMediaQuery } from '@vueuse/core';
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';

import Container from '~/components/layout/Container.vue';
import ListSkeleton from '~/components/layout/ListSkeleton.vue';
import PageSkeleton from '~/components/layout/PageSkeleton.vue';
import PageTabsSkeleton from '~/components/layout/PageTabsSkeleton.vue';
import PageBreadcrumb from '~/components/layout/scaffold/PageBreadcrumb.vue';
import { Skeleton } from '~/components/ui/skeleton';
import type { PipelineStatus, Repo } from '~/lib/api/types';

import PipelineBodySkeleton from './PipelineBodySkeleton.vue';
import PipelineStatusIcon from './PipelineStatusIcon.vue';

const props = defineProps<{
  repo?: Repo;
  pipelineId: string;
  message?: string;
  status?: PipelineStatus;
}>();

const isPhone = useMediaQuery('(max-width: 47.99rem)');
const route = useRoute();
const { t } = useI18n();

const showsTasks = computed(() => route.name === 'repo-pipeline' || route.name === 'repo-pipeline-graph');
const breadcrumb = computed(() =>
  props.repo
    ? [
        { label: props.repo.owner, to: { name: 'org', params: { orgId: props.repo.org_id } } },
        { label: props.repo.name, to: { name: 'repo' } },
        { label: t('repo.pipeline.pipeline', { pipelineId: props.pipelineId }) },
      ]
    : [],
);
</script>
