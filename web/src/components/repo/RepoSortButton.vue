<template>
  <SortMenu :model-value="sortBy" :options="options" @update:model-value="$emit('update:sortBy', $event)" />
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import SortMenu from '~/components/layout/SortMenu.vue';

defineProps<{ sortBy: string }>();
defineEmits<{ (event: 'update:sortBy', value: string): void }>();

const { t } = useI18n();

const options = computed(() => [
  { value: 'alphabetical', text: t('repositories.sort.alphabetical') },
  { value: 'last_pipeline', text: t('repositories.sort.last_pipeline') },
  { value: 'status', text: t('repositories.sort.status') },
]);
</script>
