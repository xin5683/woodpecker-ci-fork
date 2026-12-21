<template>
  <AlertDialog v-model:open="open">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>{{ $t('discard_changes.title') }}</AlertDialogTitle>
        <AlertDialogDescription>{{ $t('discard_changes.description') }}</AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel>{{ $t('discard_changes.keep_editing') }}</AlertDialogCancel>
        <AlertDialogAction variant="destructive" @click="$emit('discard')">
          {{ $t('discard_changes.discard') }}
        </AlertDialogAction>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>

<script lang="ts" setup>
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';

defineEmits<{
  (event: 'discard'): void;
}>();

const open = defineModel<boolean>('open', { required: true });
</script>
