<template>
  <DialogContent :class="FORM_DIALOG_CLASS">
    <slot />
  </DialogContent>
</template>

<script lang="ts" setup>
import { DialogContent } from '~/components/ui/dialog';

// Fields sit in a well below the raised dialog surface, and grow to the app's touch size on coarse pointers.
const FORM_DIALOG_CLASS = [
  'sm:max-w-[640px]',
  '[&_.font-mono]:[font-variant-ligatures:none]',
  'dark:[&_:is(input,textarea,[data-slot=select-trigger],button[role=combobox])]:bg-background',
  'dark:[&_button[role=combobox]:not(:disabled):hover]:bg-accent',
  'pointer-coarse:[&_:is(input,textarea,[data-slot=select-trigger],[data-slot=button])]:min-h-[40px]',
  'pointer-coarse:[&_[data-slot=button]]:min-w-[40px]',
];
</script>
