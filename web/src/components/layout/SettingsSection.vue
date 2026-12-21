<template>
  <section v-if="tabPanel" class="@container space-y-4">
    <component :is="`h${level}`" class="sr-only">{{ title }}</component>
    <p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p>
    <div class="grid max-w-6xl items-start gap-x-12 gap-y-6 @3xl:grid-cols-2"><slot /></div>
  </section>
  <section v-else class="grid gap-x-12 gap-y-4 not-first:border-t not-first:pt-8 lg:grid-cols-[15rem_minmax(0,42rem)]">
    <div class="flex items-start justify-between gap-3 lg:-mt-1 lg:flex-col lg:justify-start lg:gap-1">
      <div class="min-w-0">
        <component :is="`h${level}`" class="heading-group">{{ title }}</component>
        <p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p>
      </div>
      <slot name="aside" />
    </div>
    <div class="min-w-0 space-y-4"><slot /></div>
  </section>
</template>

<script setup lang="ts">
import { provideHeadingLevel, useHeadingLevel } from '~/compositions/useHeadingLevel';

defineProps<{
  title: string;
  description?: string;
  // The only section of a sub tab: the tab already names it, so the title column gives its width to the fields.
  tabPanel?: boolean;
}>();

const level = useHeadingLevel();
provideHeadingLevel(level + 1);
</script>
