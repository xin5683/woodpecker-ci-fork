<template>
  <Scaffold v-if="isPage" :description="description">
    <template #title>
      <span class="flex items-center gap-1">
        {{ title }} <DocsLink v-if="docsUrl" :topic="title" :url="docsUrl" />
      </span>
    </template>
    <template v-if="$slots.titleBadge" #titleSuffix><slot name="titleBadge" /></template>
    <template v-if="$slots.headerActions || $slots.titleActions" #headerActions>
      <slot name="titleActions" />
      <slot name="headerActions" />
    </template>
    <div class="space-y-6">
      <slot name="headerEnd" />
      <slot />
    </div>
  </Scaffold>

  <section v-else class="w-full space-y-6">
    <div class="flex flex-col justify-center">
      <div class="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
        <div class="min-w-0">
          <component :is="`h${level}`" class="heading-section flex flex-wrap items-center gap-2">
            <span class="flex items-center gap-1">
              {{ title }} <DocsLink v-if="docsUrl" :topic="title" :url="docsUrl" />
            </span>
            <slot v-if="$slots.titleBadge" name="titleBadge" />
          </component>
          <p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p>
        </div>
        <div
          v-if="$slots.headerActions || $slots.titleActions"
          class="header-actions flex flex-wrap items-center gap-2"
        >
          <slot name="titleActions" />
          <slot name="headerActions" />
        </div>
      </div>
      <slot name="headerEnd" />
    </div>
    <slot />
  </section>
</template>

<script setup lang="ts">
import { inject } from 'vue';

import DocsLink from '~/components/atomic/DocsLink.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import { provideHeadingLevel, useHeadingLevel } from '~/compositions/useHeadingLevel';
import { scaffoldKey } from '~/components/layout/scaffold/scaffold-key';

defineProps<{
  title: string;
  description?: string;
  docsUrl?: string;
}>();

// Rendered on its own it is the page, with the page header. Inside a page that already
// has one, such as a settings tab, it is a section of that page.
const isPage = !inject(scaffoldKey, false);
const level = useHeadingLevel();
if (!isPage) {
  provideHeadingLevel(level + 1);
}
</script>
