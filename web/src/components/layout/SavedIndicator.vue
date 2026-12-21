<template>
  <span role="status" class="flex shrink-0 items-center gap-1.5 text-sm text-muted-foreground">
    <template v-if="visible">
      <Icon name="ph:check" class="size-4 text-status-success" />
      {{ $t('saved') }}
    </template>
  </span>
</template>

<script lang="ts" setup>
import { useTimeoutFn } from '@vueuse/core';
import { watch } from 'vue';

import Icon from '~/components/atomic/Icon.vue';

const props = defineProps<{
  // The preferences this confirms: they apply and persist on change, without a save button.
  value: unknown;
}>();

const visible = defineModel<boolean>('visible', { default: false });
const { start } = useTimeoutFn(() => (visible.value = false), 2000, { immediate: false });

watch(
  () => props.value,
  () => {
    visible.value = true;
    start();
  },
  { deep: true },
);
</script>
