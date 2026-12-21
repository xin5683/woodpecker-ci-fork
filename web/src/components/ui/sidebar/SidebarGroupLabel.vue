<template>
  <Primitive
    data-slot="sidebar-group-label"
    data-sidebar="group-label"
    :as="as"
    :as-child="asChild"
    :class="
      cn(
        'ui-label text-sidebar-foreground/65 ring-sidebar-ring flex h-8 shrink-0 items-center rounded-md px-2.5 text-xs font-medium outline-hidden transition-[margin,opacity,color,background-color] duration-200 ease-out focus-visible:ring-2 focus-visible:ring-inset [&>svg]:size-3.5 [&>svg]:shrink-0',
        'group-data-[collapsible=icon]:pointer-events-none group-data-[collapsible=icon]:-mt-8 group-data-[collapsible=icon]:opacity-0 group-data-[collapsible=icon]:duration-100',
        props.class,
      )
    "
  >
    <slot />
  </Primitive>
</template>

<script setup lang="ts">
import type { PrimitiveProps } from 'reka-ui';
import type { HTMLAttributes } from 'vue';
import { Primitive } from 'reka-ui';
import { cn } from '~/lib/utils';

const props = defineProps<
  PrimitiveProps & {
    class?: HTMLAttributes['class'];
  }
>();
</script>
