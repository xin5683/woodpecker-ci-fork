<template>
  <div role="grid" :aria-label="label" :aria-describedby="hintId">
    <div role="row" class="sr-only">
      <span v-for="(column, index) in columns" :key="column" role="columnheader" :aria-colindex="index + 1">{{
        column
      }}</span>
    </div>
    <span :id="hintId" hidden>{{ $t('list_rows.keyboard_hint') }}</span>
    <slot />
  </div>
</template>

<script lang="ts" setup>
import { useId } from 'vue';

defineProps<{
  label: string;
  columns: string[];
}>();

const hintId = useId();
</script>
