<template>
  <div class="min-w-0" :title="schedule">
    <p v-if="description" class="truncate text-sm">{{ description }}</p>
    <code
      class="inline-block max-w-full truncate align-bottom text-xs"
      :class="description ? 'text-muted-foreground' : 'rounded bg-muted px-1.5 py-0.5'"
      >{{ schedule }}</code
    >
  </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import { describeCronSchedule } from '~/components/repo/cron/cron-format';

const props = defineProps<{
  schedule: string;
}>();

const { t, locale } = useI18n();
const description = computed(() => describeCronSchedule(props.schedule, { t, locale: locale.value }));
</script>
