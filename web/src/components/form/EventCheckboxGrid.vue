<template>
  <div role="group" tabindex="-1" class="grid grid-cols-2 gap-x-3 outline-none sm:grid-cols-4">
    <label
      v-for="option in options"
      :key="option.value"
      :for="`${idPrefix}-${option.value}`"
      class="-mx-1 flex min-h-[32px] cursor-pointer items-center gap-3 rounded-md px-1 text-sm font-normal hover:bg-muted/50 pointer-coarse:min-h-[44px]"
      :data-testid="rowTestid"
    >
      <Checkbox
        :id="`${idPrefix}-${option.value}`"
        :checked="modelValue.includes(option.value)"
        @update:checked="(checked: boolean | 'indeterminate') => toggle(option.value, checked === true)"
      />
      {{ option.text }}
    </label>
  </div>
</template>

<script lang="ts" setup generic="T extends string">
import { Checkbox } from '~/components/ui/checkbox';

const props = defineProps<{
  modelValue: T[];
  options: { value: T; text: string }[];
  idPrefix: string;
  rowTestid?: string;
}>();

const emit = defineEmits<{
  (event: 'update:modelValue', value: T[]): void;
}>();

function toggle(event: T, checked: boolean) {
  const others = props.modelValue.filter((value) => value !== event);
  emit('update:modelValue', checked ? [...others, event] : others);
}
</script>
