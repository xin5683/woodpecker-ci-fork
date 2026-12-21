<template>
  <component :is="`h${level}`" :class="cn('text-lg font-semibold leading-none tracking-tight', $attrs.class ?? '')">
    <slot />
  </component>
</template>

<script setup lang="ts">
import { useHeadingLevel } from '~/compositions/useHeadingLevel';
import { cn } from '~/lib/utils';

const level = useHeadingLevel();
</script>
