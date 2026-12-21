<template>
  <div :class="cn(tableResizeHandleClass, { 'opacity-100 after:bg-primary': active })" />
</template>

<script setup lang="ts">
import { cn } from '~/lib/utils';

import { tableResizeHandleClass } from '.';

defineProps<{
  active?: boolean;
}>();
</script>
