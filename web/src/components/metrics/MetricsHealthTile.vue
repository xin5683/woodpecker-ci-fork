<template>
  <Card>
    <CardContent class="flex flex-col gap-1">
      <StatTile :label="label" :value="value" :value-class="valueClass" />
      <p v-if="detail" class="text-sm text-muted-foreground">{{ detail }}</p>
      <p v-if="changeText" class="flex items-center gap-1 text-sm text-muted-foreground">
        <Icon v-if="changeIcon" :name="changeIcon" class="size-3.5 shrink-0" />
        {{ changeText }}
      </p>
    </CardContent>
  </Card>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import StatTile from '~/components/layout/StatTile.vue';
import { percentChange } from '~/components/metrics/metrics-health';
import { Card, CardContent } from '~/components/ui/card';

const props = defineProps<{
  label: string;
  value: string | number;
  valueClass?: string;
  detail?: string;
  current?: number;
  previous?: number;
}>();

const { t, n } = useI18n();

const change = computed(() => (props.current === undefined ? undefined : percentChange(props.current, props.previous)));

const changeIcon = computed(() => {
  if (change.value === undefined || Math.round(change.value) === 0) return undefined;
  return change.value > 0 ? 'ph:arrow-up' : 'ph:arrow-down';
});

const changeText = computed(() => {
  if (props.previous === undefined) return undefined;
  if (change.value === undefined) return t('metrics.health.no_baseline');
  const rounded = Math.round(change.value);
  if (rounded === 0) return t('metrics.health.flat');
  const percent = n(Math.abs(rounded) / 100, { style: 'percent' });
  return rounded > 0 ? t('metrics.health.up', { percent }) : t('metrics.health.down', { percent });
});
</script>
