<template>
  <div class="space-y-1">
    <label :for="`var-${variable.name}`" class="text-sm font-medium">
      {{ variable.name }}
      <span v-if="variable.required" class="text-destructive">{{ $t('repo.manual_pipeline.variables.required') }}</span>
    </label>
    <p v-if="sources && sources.length > 0" class="text-xs text-muted-foreground">
      {{ $t('repo.manual_pipeline.variables.used_by', { workflows: sources.join(', ') }) }}
    </p>
    <p v-if="variable.description" class="text-xs text-muted-foreground">{{ variable.description }}</p>
    <Select
      v-if="variable.options && variable.options.length > 0"
      :model-value="modelValue"
      @update:model-value="(val) => $emit('update:modelValue', String(val))"
    >
      <SelectTrigger :id="`var-${variable.name}`" class="h-8 w-full">
        <SelectValue :placeholder="$t('repo.manual_pipeline.variables.select')" />
      </SelectTrigger>
      <SelectContent>
        <SelectItem v-for="option in variable.options" :key="option" :value="option">
          {{ option }}
        </SelectItem>
      </SelectContent>
    </Select>
    <Input
      v-else
      :id="`var-${variable.name}`"
      :model-value="modelValue"
      :placeholder="$t('repo.manual_pipeline.variables.value')"
      :aria-invalid="mismatch !== undefined || undefined"
      :aria-describedby="mismatch !== undefined ? `var-${variable.name}-error` : undefined"
      @update:model-value="(val) => $emit('update:modelValue', String(val))"
    />
    <p v-if="mismatch !== undefined" :id="`var-${variable.name}-error`" class="text-xs text-destructive">
      {{ $t('repo.manual_pipeline.variables.pattern_mismatch', { pattern: mismatch }) }}
    </p>
  </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';

import { mismatchedPattern } from '~/components/layout/popups/manualVariableGroups';
import type { ManualVariable } from '~/lib/api/types';
import { Input } from '~/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select';

const props = defineProps<{
  variable: ManualVariable;
  modelValue: string;
  sources?: string[];
}>();

defineEmits<{
  (e: 'update:modelValue', value: string): void;
}>();

const mismatch = computed(() => mismatchedPattern(props.variable, props.modelValue));
</script>
