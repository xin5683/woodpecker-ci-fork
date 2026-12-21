<template>
  <Sonner
    class="toaster group"
    v-bind="props"
    :position="props.position?.endsWith('center') ? 'bottom-center' : 'bottom-right'"
    :style="{
      '--normal-bg': 'var(--popover)',
      '--normal-text': 'var(--popover-foreground)',
      '--normal-border': 'var(--border)',
    }"
  />
</template>

<script lang="ts" setup>
import type { ToasterProps } from 'vue-sonner';
import { Toaster as Sonner } from 'vue-sonner';

const props = defineProps<ToasterProps>();
</script>
