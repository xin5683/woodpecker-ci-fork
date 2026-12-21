<template>
  <TabsTrigger
    data-slot="tabs-trigger"
    v-bind="delegatedProps"
    :class="
      cn(
        segmented
          ? 'group/tab flex shrink-0 cursor-pointer items-center whitespace-nowrap rounded-sm text-muted-foreground transition-colors outline-none hover:text-foreground data-[state=active]:bg-background data-[state=active]:text-foreground data-[state=active]:shadow-xs'
          : tabItemClass,
        'disabled:pointer-events-none disabled:opacity-50',
        !segmented && 'data-[state=active]:border-primary data-[state=active]:text-foreground',
      )
    "
  >
    <span :class="cn(tabLabelClass, props.class)">
      <slot />
    </span>
  </TabsTrigger>
</template>

<script setup lang="ts">
import type { TabsTriggerProps } from 'reka-ui';
import type { HTMLAttributes } from 'vue';
import { reactiveOmit } from '@vueuse/core';
import { TabsTrigger } from 'reka-ui';
import { cn } from '~/lib/utils';

import { tabItemClass, tabLabelClass } from '.';

const props = defineProps<TabsTriggerProps & { class?: HTMLAttributes['class']; segmented?: boolean }>();

const delegatedProps = reactiveOmit(props, 'class', 'segmented');
</script>
