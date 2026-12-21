<template>
  <TabsList
    data-slot="tabs-list"
    v-bind="delegatedProps"
    :class="
      cn(
        segmented
          ? 'inline-flex max-w-full items-center gap-0.5 rounded-md border border-border bg-muted p-0.5'
          : 'flex max-w-full items-center gap-0 overflow-x-auto [scrollbar-width:none] shadow-[inset_0_-1px_0_var(--border)] md:gap-1',
        props.class,
      )
    "
  >
    <slot />
  </TabsList>
</template>

<script setup lang="ts">
import type { TabsListProps } from 'reka-ui';
import type { HTMLAttributes } from 'vue';
import { reactiveOmit } from '@vueuse/core';
import { TabsList } from 'reka-ui';
import { cn } from '~/lib/utils';

const props = defineProps<TabsListProps & { class?: HTMLAttributes['class']; segmented?: boolean }>();

const delegatedProps = reactiveOmit(props, 'class', 'segmented');
</script>
