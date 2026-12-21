<template>
  <span role="status" data-testid="unsaved-changes" class="flex items-center gap-1.5 text-sm text-muted-foreground">
    <span class="size-2 rounded-full bg-warning" aria-hidden="true" />
    {{ count ? $t('unsaved_changes_count', { count }, count) : $t('unsaved_changes') }}
  </span>
</template>

<script lang="ts" setup>
defineProps<{
  count?: number;
}>();
</script>
