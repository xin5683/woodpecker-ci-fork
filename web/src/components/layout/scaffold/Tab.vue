<template><span ref="anchor" hidden /></template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { RouteLocationRaw } from 'vue-router';

import type { IconNames } from '~/components/atomic/Icon.types';
import { useTabsClient } from '~/compositions/useTabs';

const props = withDefaults(
  defineProps<{
    to: RouteLocationRaw;
    title: string;
    count?: number;
    icon?: IconNames;
    iconSize?: string;
    iconClass?: string;
    matchChildren?: boolean;
  }>(),
  {
    iconSize: '1.3rem',
  },
);

const { registerTab, unregisterTab, updateTab } = useTabsClient();
const anchor = ref<HTMLElement>();
const id = Symbol('tab');

function entry() {
  return {
    to: props.to,
    title: props.title,
    count: props.count,
    icon: props.icon,
    iconSize: props.iconSize,
    iconClass: props.iconClass,
    matchChildren: props.matchChildren,
  };
}

onMounted(() => registerTab({ ...entry(), id, anchor: anchor.value }));
onBeforeUnmount(() => unregisterTab(id));

// The registered entry follows the props, e.g. a link carrying the selected step or
// a count that arrives after the tab appeared.
watch(
  () => entry(),
  (tab) => updateTab(id, tab),
);
</script>
