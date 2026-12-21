<template>
  <Dialog :open="open" @update:open="(value) => emit('update:open', value)">
    <DialogContent data-testid="pipeline-cancel-dialog">
      <DialogHeader>
        <DialogTitle>{{ $t('list_rows.cancel_pipeline', { number: pipelineNumber }) }}</DialogTitle>
        <DialogDescription>{{ $t('list_rows.cancel_description') }}</DialogDescription>
      </DialogHeader>
      <DialogFooter>
        <Button variant="outline" :disabled="pending" @click="emit('update:open', false)">
          {{ $t('list_rows.keep_running') }}
        </Button>
        <Button
          variant="destructive"
          data-testid="pipeline-cancel-confirm"
          :disabled="pending"
          :aria-busy="pending"
          @click="emit('confirm')"
        >
          <Icon v-if="pending" name="spinner" class="animate-spin" />
          {{ $t('repo.pipeline.actions.cancel') }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '~/components/ui/dialog';

defineProps<{
  open: boolean;
  pipelineNumber: number | string;
  pending?: boolean;
}>();

const emit = defineEmits<{
  'update:open': [open: boolean];
  confirm: [];
}>();
</script>
