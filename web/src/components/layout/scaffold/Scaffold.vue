<template>
  <div class="flex min-h-0 min-w-0 flex-1 flex-col" :class="{ 'overflow-hidden': fluidContent }">
    <Header
      :go-back="goBack"
      :enable-tabs="enableTabs"
      :full-width="fullWidthHeader"
      :description="description"
      :compact-title="compactTitle"
    >
      <template v-if="$slots.breadcrumb" #breadcrumb><slot name="breadcrumb" /></template>
      <template #title><slot name="title" /></template>
      <template v-if="$slots.titleSuffix" #titleSuffix><slot name="titleSuffix" /></template>
      <template v-if="$slots.subtitle" #subtitle><slot name="subtitle" /></template>
      <template v-if="$slots.headerActions" #headerActions><slot name="headerActions" /></template>
      <template v-if="$slots.tabActions" #tabActions><slot name="tabActions" /></template>
      <template v-if="$slots.tabs" #tabs><slot name="tabs" /></template>
    </Header>
    <div v-if="$slots.toolbar" class="mx-auto box-border w-full max-w-8xl shrink-0 px-3 pt-3 sm:px-4 md:pt-4">
      <slot name="toolbar" />
    </div>
    <!-- When fluidContent is true, don't wrap in ScrollArea - let children handle their own scrolling -->
    <div v-if="fluidContent" class="flex-1 min-h-0 w-full overflow-hidden flex flex-col">
      <slot />
    </div>
    <ScrollArea v-else class="flex-1 h-full w-full max-w-full overflow-x-hidden">
      <Container>
        <slot />
      </Container>
    </ScrollArea>
  </div>
</template>

<script setup lang="ts">
import { provide } from 'vue';

import Container from '~/components/layout/Container.vue';
import { ScrollArea } from '~/components/ui/scroll-area';
import { provideHeadingLevel } from '~/compositions/useHeadingLevel';
import { useTabsProvider } from '~/compositions/useTabs';

import Header from './Header.vue';
import { scaffoldKey } from './scaffold-key';

const props = defineProps<{
  // Header
  goBack?: () => void;
  fullWidthHeader?: boolean;
  description?: string;
  compactTitle?: boolean;

  // Tabs
  enableTabs?: boolean;

  // Content
  fluidContent?: boolean;
}>();

if (props.enableTabs) {
  useTabsProvider();
}

provideHeadingLevel(2);
provide(scaffoldKey, true);
</script>
