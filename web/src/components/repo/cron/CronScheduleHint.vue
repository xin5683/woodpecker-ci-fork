<template>
  <p v-if="schedule?.trim()" class="text-xs" :class="description ? 'text-foreground' : 'text-muted-foreground'">
    {{ description ?? $t('repo.settings.crons.plain.no_summary') }}
  </p>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import { describeCronSchedule } from '~/components/repo/cron/cron-format';

const props = defineProps<{
  schedule?: string;
}>();

const { t, locale } = useI18n();
const description = computed(() => describeCronSchedule(props.schedule, { t, locale: locale.value }));
</script>
