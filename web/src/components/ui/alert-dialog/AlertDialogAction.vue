<template>
  <button
    v-if="held"
    type="button"
    data-slot="alert-dialog-action"
    :disabled="disabled || isPending"
    :aria-busy="isPending || undefined"
    :class="cn(buttonVariants({ variant }), props.class)"
    @click="confirm"
  >
    <Icon v-if="isPending" name="spinner" class="size-4 animate-spin" />
    <slot />
  </button>
  <AlertDialogAction
    v-else
    v-bind="delegatedProps"
    :class="cn(buttonVariants({ variant }), props.class)"
    @click="emit('click', $event)"
  >
    <slot />
  </AlertDialogAction>
</template>

<script setup lang="ts">
import type { AlertDialogActionProps } from 'reka-ui';
import type { HTMLAttributes } from 'vue';
import { reactiveOmit } from '@vueuse/core';
import { AlertDialogAction, injectDialogRootContext } from 'reka-ui';
import { computed, inject, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import Icon from '~/components/atomic/Icon.vue';
import { cn } from '~/lib/utils';
import type { ButtonVariants } from '~/components/ui/button';
import { buttonVariants } from '~/components/ui/button';
import { alertDialogPendingKey } from './pending';

const props = withDefaults(
  defineProps<
    AlertDialogActionProps & {
      class?: HTMLAttributes['class'];
      variant?: ButtonVariants['variant'];
      disabled?: boolean;
      /** The write to run. The dialog stays open, with a spinner, until it settles, and stays open if it rejects. */
      action?: () => unknown;
      /** For a write the parent runs on `click`: the dialog stays open until this goes back to false. */
      loading?: boolean;
    }
  >(),
  { loading: undefined },
);

const emit = defineEmits<{
  (event: 'click', value: MouseEvent): void;
}>();

const delegatedProps = reactiveOmit(props, 'class', 'variant', 'disabled', 'action', 'loading');

const root = injectDialogRootContext();
const sharedPending = inject(alertDialogPendingKey, undefined);

const held = computed(() => props.action !== undefined || props.loading !== undefined);
const running = ref(false);
const isPending = computed(() => running.value || props.loading === true);
watch(isPending, (pending) => sharedPending && (sharedPending.value = pending), { immediate: true });
onBeforeUnmount(() => sharedPending && (sharedPending.value = false));

let confirmed = false;
function close() {
  confirmed = false;
  root.onOpenChange(false);
}

async function confirm(event: MouseEvent) {
  if (isPending.value) return;
  confirmed = true;
  emit('click', event);

  if (props.action === undefined) {
    await nextTick();
    if (confirmed && props.loading !== true) close();
    return;
  }

  running.value = true;
  try {
    // useAsyncAction reports a failure by resolving false rather than rejecting.
    if ((await props.action()) === false) {
      confirmed = false;
      return;
    }
    close();
  } catch {
    confirmed = false;
  } finally {
    running.value = false;
  }
}

watch(
  () => props.loading,
  (loading, wasLoading) => {
    if (wasLoading && !loading && confirmed) close();
  },
);
</script>
