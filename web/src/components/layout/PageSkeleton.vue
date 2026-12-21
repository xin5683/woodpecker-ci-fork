<template>
  <Scaffold
    :enable-tabs="enableTabs"
    :go-back="goBack"
    :full-width-header="fullWidthHeader"
    :compact-title="compactTitle"
    :fluid-content="fluidContent"
    role="status"
    aria-busy="true"
    data-testid="page-skeleton"
  >
    <template v-if="$slots.breadcrumb" #breadcrumb><slot name="breadcrumb" /></template>
    <template #title>
      <slot name="title"><Skeleton class="h-[25px] w-64 max-w-full" /></slot>
    </template>
    <template v-if="$slots.headerActions" #headerActions><slot name="headerActions" /></template>
    <template v-if="$slots.tabs" #tabs><slot name="tabs" /></template>
    <template v-if="$slots.tabActions" #tabActions><slot name="tabActions" /></template>
    <template v-if="$slots.toolbar" #toolbar><slot name="toolbar" /></template>
    <span class="sr-only">{{ $t('loading') }}</span>
    <slot><ListSkeleton :header="false" /></slot>
  </Scaffold>
</template>

<script lang="ts" setup>
import { Skeleton } from '~/components/ui/skeleton';

import ListSkeleton from './ListSkeleton.vue';
import Scaffold from './scaffold/Scaffold.vue';

// The real page header with placeholders in it, so what the route already knows stays on
// screen and the content below starts where it will end up.
defineProps<{
  enableTabs?: boolean;
  goBack?: () => void;
  fullWidthHeader?: boolean;
  compactTitle?: boolean;
  fluidContent?: boolean;
}>();
</script>
