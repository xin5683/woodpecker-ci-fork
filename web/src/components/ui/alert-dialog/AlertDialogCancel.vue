<template>
  <AlertDialogCancel
    v-bind="delegatedProps"
    :disabled="pending"
    :class="cn(buttonVariants({ variant: 'outline' }), 'mt-2 sm:mt-0', props.class)"
  >
    <slot />
  </AlertDialogCancel>
</template>

<script setup lang="ts">
import type { AlertDialogCancelProps } from 'reka-ui';
import type { HTMLAttributes } from 'vue';
import { reactiveOmit } from '@vueuse/core';
import { AlertDialogCancel } from 'reka-ui';
import { inject } from 'vue';
import { cn } from '~/lib/utils';
import { buttonVariants } from '~/components/ui/button';
import { alertDialogPendingKey } from './pending';

const props = defineProps<AlertDialogCancelProps & { class?: HTMLAttributes['class'] }>();

const delegatedProps = reactiveOmit(props, 'class');

const pending = inject(alertDialogPendingKey, undefined);
</script>
