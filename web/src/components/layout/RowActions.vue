<template>
  <div class="row-actions flex items-center justify-end gap-1" data-testid="row-actions">
    <Button
      v-if="inline"
      variant="ghost"
      size="icon-sm"
      class="size-8"
      :title="inline.label"
      :aria-label="`${inline.label}: ${name}`"
      :disabled="inline.disabled || inline.loading"
      @click="inline.onSelect"
    >
      <Icon
        :name="inline.loading ? 'spinner' : inline.icon"
        class="size-4"
        :class="{ 'animate-spin': inline.loading }"
      />
    </Button>
    <DropdownMenu v-if="actions.length > 0">
      <DropdownMenuTrigger as-child>
        <Button
          variant="ghost"
          size="icon-sm"
          class="size-8"
          :aria-label="$t('actions_for', { name })"
          :title="$t('actions')"
          :disabled="disabled"
        >
          <Icon :name="loading ? 'spinner' : 'dots'" class="size-4" :class="{ 'animate-spin': loading }" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem
          v-for="action in actions"
          :key="action.label"
          :class="{ 'text-destructive focus:text-destructive': action.destructive }"
          :disabled="action.disabled"
          @select="action.onSelect"
        >
          <Icon :name="action.icon" class="mr-2 size-4" :class="{ 'text-destructive': action.destructive }" />
          {{ action.label }}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  </div>
</template>

<script lang="ts" setup>
import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';

export interface RowAction {
  label: string;
  icon: IconNames;
  onSelect: () => void;
  destructive?: boolean;
  disabled?: boolean;
  loading?: boolean;
}

defineProps<{
  /** What the row is, so each control is named for it rather than a bare "Actions". */
  name: string;
  /** The one frequent action that earns a visible button. */
  inline?: RowAction;
  /** Everything else, destructive actions included. */
  actions: RowAction[];
  disabled?: boolean;
  loading?: boolean;
}>();
</script>
