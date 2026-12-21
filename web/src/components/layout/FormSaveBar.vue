<template>
  <div
    :class="
      (showControls || savedVisible) &&
      'sticky bottom-0 z-10 -mx-1 flex flex-wrap items-center gap-3 border-t bg-background/95 px-1 py-3 backdrop-blur'
    "
    data-testid="form-save-bar"
  >
    <template v-if="showControls">
      <slot />
      <Button
        v-if="dirty && canDiscard"
        type="button"
        variant="ghost"
        data-testid="form-discard"
        @click="$emit('discard')"
      >
        {{ $t('discard_changes.discard') }}
      </Button>
      <UnsavedLabel v-if="dirty" :count="count" />
    </template>
    <!-- Stays mounted so that a screen reader announces the change. -->
    <SavedIndicator v-model:visible="savedVisible" :value="savedCount" />
    <p role="alert" class="basis-full text-sm text-destructive empty:sr-only" data-testid="form-save-error">
      {{ dirty ? error : '' }}
    </p>
  </div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';

import SavedIndicator from '~/components/layout/SavedIndicator.vue';
import UnsavedLabel from '~/components/layout/UnsavedLabel.vue';
import { Button } from '~/components/ui/button';

const props = defineProps<{
  dirty: boolean;
  // Leave the bar out until there is something to save.
  hideWhenClean?: boolean;
  count?: number;
  // Raise this after each successful save to confirm it.
  savedCount?: number;
  canDiscard?: boolean;
  // Why the last save failed. Stays until the parent clears it.
  error?: string;
}>();

defineEmits<{
  (event: 'discard'): void;
}>();

const savedVisible = ref(false);
const showControls = computed(() => props.dirty || !props.hideWhenClean);
</script>
