<template>
  <div class="flex flex-col gap-1">
    <span class="text-sm text-muted-foreground">{{ label }}</span>
    <span class="text-2xl font-semibold tabular-nums" :class="valueClass ?? 'text-foreground'">{{ value }}</span>
  </div>
</template>

<script lang="ts" setup>
defineProps<{
  label: string;
  value: string | number;
  valueClass?: string;
}>();
</script>
