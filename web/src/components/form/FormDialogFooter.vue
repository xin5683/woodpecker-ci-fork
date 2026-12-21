<template>
  <DialogFooter class="flex-row items-center justify-end">
    <div v-if="$slots.leading" class="mr-auto min-w-0">
      <slot name="leading" />
    </div>
    <Button type="button" variant="outline" @click="emit('cancel')">
      {{ $t('cancel') }}
    </Button>
    <Button type="submit" :disabled="saving">
      <Icon v-if="saving" name="spinner" class="mr-2 size-4 animate-spin" />
      {{ submitLabel }}
    </Button>
  </DialogFooter>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import { DialogFooter } from '~/components/ui/dialog';

defineProps<{
  submitLabel: string;
  saving?: boolean;
}>();

const emit = defineEmits<{
  (event: 'cancel'): void;
}>();
</script>
