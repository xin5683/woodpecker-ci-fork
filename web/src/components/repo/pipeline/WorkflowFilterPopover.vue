<template>
  <NameFilterPopover
    v-model="model"
    icon="ph:flow-arrow"
    :label="$t('repo.pipeline.filter.workflows')"
    :names="names"
  />
</template>

<script setup lang="ts">
import { ref, watch } from 'vue';

import NameFilterPopover from './NameFilterPopover.vue';

import useApiClient from '~/compositions/useApiClient';
import type { Repo } from '~/lib/api/types';

const props = defineProps<{ repo: Repo }>();
const model = defineModel<string[]>({ required: true });
const api = useApiClient();
const names = ref<string[]>([]);

watch(
  () => props.repo.id,
  async (id, _, onCleanup) => {
    let stale = false;
    onCleanup(() => {
      stale = true;
    });
    names.value = [];
    try {
      const result = await api.getWorkflowNames(id, { silent: true });
      if (!stale) names.value = result;
    } catch {
      // A repository without workflow history has no filters to show.
    }
  },
  { immediate: true },
);
</script>
