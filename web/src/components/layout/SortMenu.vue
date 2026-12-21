<template>
  <DropdownMenu :modal="false">
    <DropdownMenuTrigger as-child>
      <Button
        variant="outline"
        size="sm"
        class="h-8"
        v-bind="$attrs"
        :aria-label="$t('sort_by', { value: current })"
        data-testid="sort-menu"
      >
        <Icon name="ph:arrows-down-up" class="mr-2 h-4 w-4" />
        {{ current }}
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent class="w-[200px]" align="end">
      <DropdownMenuRadioGroup
        :model-value="modelValue"
        @update:model-value="$emit('update:modelValue', String($event))"
      >
        <DropdownMenuRadioItem v-for="option in options" :key="option.value" :value="option.value">
          {{ option.text }}
        </DropdownMenuRadioItem>
      </DropdownMenuRadioGroup>
      <template v-if="descending !== undefined">
        <DropdownMenuSeparator />
        <DropdownMenuCheckboxItem :model-value="descending" @update:model-value="$emit('update:descending', $event)">
          {{ $t('sort_descending') }}
        </DropdownMenuCheckboxItem>
      </template>
    </DropdownMenuContent>
  </DropdownMenu>
</template>

<script lang="ts" setup>
import { computed } from 'vue';

import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';

defineOptions({ inheritAttrs: false });

const props = defineProps<{
  modelValue: string;
  options: { value: string; text: string }[];
  // Left out where a list has one direction per order.
  descending?: boolean;
}>();

defineEmits<{
  (event: 'update:modelValue', value: string): void;
  (event: 'update:descending', value: boolean): void;
}>();

const current = computed(() => props.options.find((option) => option.value === props.modelValue)?.text ?? '');
</script>
