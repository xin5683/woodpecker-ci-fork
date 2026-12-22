<template>
  <span
    class="inline-flex min-w-0 max-w-full text-xs font-medium"
    :title="value !== undefined ? `${label}: ${value}` : undefined"
  >
    <Badge
      :variant="labelVariant"
      :class="
        cn('min-w-0 shrink justify-start rounded-l-pill border py-0.5 pl-2 pr-1', {
          'rounded-r-pill pr-2': value === undefined,
          'border-destructive!': label === 'global secret',
          'border-yellow-500!': label === 'organization secret' || label === 'custom',
          'border-yellow-600!': label === 'type' && value === 'global',
        })
      "
    >
      <span class="truncate">{{ label }}</span>
    </Badge>
    <Badge
      v-if="value !== undefined"
      :variant="valueVariant"
      :class="
        cn('justify-start rounded-r-pill border border-l-0 py-0.5 pl-1 pr-2', {
          'min-w-16 shrink-[9999]': isLongValue,
          'border-yellow-500!':
            label === 'custom' || (label && (label.startsWith('org:') || label.startsWith('repo:'))),
          'border-yellow-600!': label === 'type' && value === 'global',
        })
      "
    >
      <span class="truncate">{{ value }}</span>
    </Badge>
  </span>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { Badge } from '~/components/ui/badge';
import type { BadgeVariants } from '~/components/ui/badge';
import { cn } from '~/lib/utils';

const props = defineProps<{
  label: string;
  value?: string | number;
}>();

// In a narrow container a long value is truncated before the label, while a short one, such as a
// version, stays whole and the label is truncated instead.
const MAX_WHOLE_VALUE_LENGTH = 12;
const isLongValue = computed(() => String(props.value ?? '').length > MAX_WHOLE_VALUE_LENGTH);

// Determine variant based on label type
const labelVariant = computed<BadgeVariants['variant']>(() => {
  if (props.label === 'global secret') return 'destructive';
  if (props.label === 'organization secret' || props.label === 'custom') return 'secondary';
  return 'outline';
});

const valueVariant = computed<BadgeVariants['variant']>(() => {
  if (props.label === 'type' && props.value === 'global') return 'secondary';
  if (props.label === 'custom' || props.label?.startsWith('org:') || props.label?.startsWith('repo:')) {
    return 'secondary';
  }
  return 'outline';
});
</script>
