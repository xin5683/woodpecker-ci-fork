<template>
  <ErrorState v-if="error && empty" :error="error" :title="errorTitle" :retrying="loading" @retry="$emit('retry')" />
  <div v-else-if="loading && empty" role="status" aria-busy="true">
    <span class="sr-only">{{ $t('loading') }}</span>
    <slot name="skeleton"><ListSkeleton /></slot>
  </div>
  <div v-else-if="empty"><slot name="empty" /></div>
  <div v-else class="space-y-3">
    <ErrorState v-if="error" compact :error="error" :title="errorTitle" :retrying="loading" @retry="$emit('retry')" />
    <slot />
  </div>
</template>

<script lang="ts" setup>
import ErrorState from './ErrorState.vue';
import ListSkeleton from './ListSkeleton.vue';

// PageState is the one way a page tells loading, failed and empty apart: `empty` says
// there is nothing to show yet, and `loading` and `error` say why. A failed refresh of
// content that is already on screen keeps the content and adds a compact notice.
defineProps<{
  loading?: boolean;
  error?: unknown;
  empty?: boolean;
  errorTitle?: string;
}>();

defineEmits<{
  retry: [];
}>();
</script>
