<template>
  <PipelinePageSkeleton v-if="pipelineId" :repo="repo" :pipeline-id="pipelineId" />
  <PageSkeleton v-else-if="route.meta.repoHeader" enable-tabs fluid-content compact-title>
    <template #title>
      <PageBreadcrumb v-if="repo" :items="[{ label: repo.owner }, { label: repo.name }]">
        <Skeleton class="size-[24px] shrink-0 pointer-coarse:size-[40px]" />
      </PageBreadcrumb>
      <Skeleton v-else class="h-[25px] w-[277px] max-w-full" />
    </template>
    <template #headerActions>
      <Skeleton v-for="action in 3" :key="action" class="size-8 pointer-coarse:size-[40px]" />
    </template>
    <template #toolbar>
      <ListToolbar search="" inert>
        <template #filters>
          <Skeleton v-for="width in FILTER_WIDTHS" :key="width" class="h-8" :style="{ width: `${width}px` }" />
        </template>
        <template #actions>
          <Skeleton class="size-8 pointer-coarse:size-[40px]" />
          <Skeleton class="h-8 w-[144px] max-md:w-[80px] pointer-coarse:h-[40px]" />
        </template>
      </ListToolbar>
    </template>
    <div class="mx-auto box-border h-full w-full max-w-8xl overflow-hidden px-3 py-4 sm:px-4">
      <PipelineItemSkeleton v-for="row in 16" :key="row" />
    </div>
  </PageSkeleton>
  <PageSkeleton v-else enable-tabs :go-back="goBack">
    <template #title>
      <PageBreadcrumb
        v-if="repo"
        :items="[{ label: repo.owner }, { label: repo.name }, { label: $t('repo.settings.settings') }]"
      />
      <Skeleton v-else class="h-[25px] w-[277px] max-w-full" />
    </template>
    <template #tabs><PageTabsSkeleton :widths="[56, 56, 64, 44, 48, 44, 56]" /></template>
    <ListSkeleton />
  </PageSkeleton>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useRoute } from 'vue-router';

import ListSkeleton from '~/components/layout/ListSkeleton.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import PageSkeleton from '~/components/layout/PageSkeleton.vue';
import PageTabsSkeleton from '~/components/layout/PageTabsSkeleton.vue';
import PageBreadcrumb from '~/components/layout/scaffold/PageBreadcrumb.vue';
import PipelineItemSkeleton from '~/components/repo/pipeline/PipelineItemSkeleton.vue';
import PipelinePageSkeleton from '~/components/repo/pipeline/PipelinePageSkeleton.vue';
import { Skeleton } from '~/components/ui/skeleton';
import { useRouteBack } from '~/compositions/useRouteBack';
import type { Repo } from '~/lib/api/types';

defineProps<{ repo?: Repo }>();

const FILTER_WIDTHS = [84, 128, 88, 120, 124];

const route = useRoute();
const goBack = useRouteBack({ name: 'repo' });

const pipelineId = computed(() => {
  const { pipelineId: id } = route.params;
  return typeof id === 'string' ? id : undefined;
});
</script>
