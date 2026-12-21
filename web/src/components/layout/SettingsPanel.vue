<template>
  <section
    :id="`settings-section-${value}`"
    :data-settings-section="value"
    class="scroll-mt-4 rounded-lg border border-border bg-card"
  >
    <header class="px-4 pt-4 pb-3 md:px-5">
      <component :is="`h${level}`" class="heading-section">{{ title }}</component>
      <p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p>
    </header>
    <div class="grid gap-5 border-t border-border px-4 py-4 md:px-5"><slot /></div>
  </section>
</template>

<script setup lang="ts">
import { provideHeadingLevel, useHeadingLevel } from '~/compositions/useHeadingLevel';

defineProps<{
  value: string;
  title: string;
  description?: string;
}>();

const level = useHeadingLevel();
provideHeadingLevel(level + 1);
</script>
