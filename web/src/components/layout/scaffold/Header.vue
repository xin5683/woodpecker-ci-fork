<template>
  <header class="border-b border-border bg-background text-foreground">
    <div
      class="mx-auto box-border flex w-full flex-col gap-1.5 overflow-x-hidden px-3 py-1.5 sm:px-4 md:gap-2 md:py-2"
      :class="{ 'max-w-8xl': !fullWidth }"
    >
      <div class="flex w-full flex-col gap-2 md:flex-row md:items-center md:justify-between md:gap-4">
        <div
          class="flex min-h-11 min-w-0 items-center gap-x-4 gap-y-2 md:flex-nowrap pointer-coarse:min-h-[46px]"
          :class="[compactTitle ? 'flex-nowrap' : 'flex-wrap', { 'justify-between': !isPipelineDetail }]"
        >
          <div class="flex min-w-0 items-center">
            <IconButton
              v-if="goBack && isPhone"
              icon="back"
              :title="$t('back')"
              class="mr-2 h-8 w-8 shrink-0"
              @click="goBack"
            />
            <div class="flex min-w-0 flex-col">
              <slot name="breadcrumb" />
              <div class="flex min-w-0 items-center gap-x-2">
                <h1 class="heading-page flex min-h-7 min-w-0 items-center gap-x-2">
                  <slot name="title" />
                </h1>
                <span
                  v-if="$slots.titleSuffix && !isPhone"
                  class="flex flex-wrap items-center gap-2 text-sm font-normal text-muted-foreground"
                >
                  <slot name="titleSuffix" />
                </span>
              </div>
              <div
                v-if="$slots.subtitle"
                class="mt-1 flex min-w-0 flex-wrap items-center gap-x-3.5 gap-y-1 text-sm text-muted-foreground tabular-nums"
                data-testid="header-subtitle"
              >
                <slot name="subtitle" />
              </div>
            </div>
          </div>
          <!-- Rendered once, in one place or the other: dialogs live in this slot. -->
          <div
            v-if="$slots.headerActions && showActionsInTitleRow"
            class="flex min-w-0 max-w-full items-center gap-x-2"
            :class="[{ 'shrink-0': compactTitle }, { 'header-actions': !isPipelineDetail }]"
          >
            <slot name="headerActions" />
          </div>
        </div>
        <div
          v-if="$slots.headerActions && !showActionsInTitleRow"
          class="flex min-w-0 items-center gap-x-2 md:justify-end"
          :class="isPipelineDetail ? 'md:shrink-0' : 'header-actions md:shrink-0'"
        >
          <slot name="headerActions" />
        </div>
      </div>

      <p v-if="description" class="-mt-1.5 truncate md:-mt-2 text-sm text-muted-foreground" :title="description">
        {{ description }}
      </p>
      <div
        v-if="$slots.titleSuffix && isPhone"
        class="flex flex-wrap items-center gap-2 text-sm font-normal text-muted-foreground"
      >
        <slot name="titleSuffix" />
      </div>

      <div v-if="showTabsRow" class="flex w-full flex-col gap-2 md:flex-row md:items-center md:gap-0">
        <slot name="tabs">
          <Tabs
            class="order-2 md:order-0"
            :class="
              isPipelineDetail ? 'md:flex-1 md:min-w-0' : $slots.tabActions ? 'md:grow-0 md:shrink-0' : 'shrink-0'
            "
          />
        </slot>
        <div
          v-if="$slots.tabActions"
          class="order-1 md:order-1 w-full"
          :class="isPipelineDetail ? 'md:w-auto md:ml-4' : 'md:flex-1'"
        >
          <slot name="tabActions" />
        </div>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import { useMediaQuery } from '@vueuse/core';
import { computed, useSlots } from 'vue';
import { useRoute } from 'vue-router';

import IconButton from '~/components/atomic/IconButton.vue';
import { useTabsClient } from '~/compositions/useTabs';

import Tabs from './Tabs.vue';

const props = defineProps<{
  goBack?: () => void;
  enableTabs?: boolean;
  fullWidth?: boolean;
  description?: string;
  /** Truncate the title on a phone so it shares one line with the actions. */
  compactTitle?: boolean;
}>();

const route = useRoute();

// Check if we're on a pipeline detail page
const isPipelineDetail = computed(() => {
  return route.name?.toString().startsWith('repo-pipeline');
});

const isPhone = useMediaQuery('(max-width: 47.99rem)');
const showActionsInTitleRow = computed(() => isPhone.value && !isPipelineDetail.value);

const slots = useSlots();
const tabs = props.enableTabs ? useTabsClient().tabs : undefined;
// A page with no tab of its own leaves no empty row behind.
const showTabsRow = computed(() => !!(slots.tabs || slots.tabActions || tabs?.value.length));
</script>
