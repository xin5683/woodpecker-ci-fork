<template>
  <EmptyState icon="ph:magnifying-glass" :title="$t('list_toolbar.no_match')">
    <Button variant="outline" size="sm" @click="$emit('clear')">{{ $t('clear_filters') }}</Button>
  </EmptyState>
</template>

<script lang="ts" setup>
import EmptyState from '~/components/layout/EmptyState.vue';
import { Button } from '~/components/ui/button';

defineEmits<{
  (event: 'clear'): void;
}>();
</script>
