<!--
  A cron pipeline is titled after its job, which may run a workflow of another name,
  so the jobs get a filter of their own next to the workflows.
-->
<template>
  <NameFilterPopover v-model="model" icon="stopwatch" :label="$t('repo.pipeline.filter.cron_jobs')" :names="names" />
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
      const crons = await api.getCronList(id, { perPage: 50 }, { silent: true });
      if (!stale) names.value = (crons ?? []).map((cron) => cron.name).toSorted((a, b) => a.localeCompare(b));
    } catch {
      // Crons are not visible to every user, and the filter is optional.
    }
  },
  { immediate: true },
);
</script>
