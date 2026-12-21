<template>
  <TooltipProvider :delay-duration="TOOLTIP_DELAY_MS" ignore-non-keyboard-focus>
    <Tooltip :disabled="!title || disabled || isLoading">
      <TooltipTrigger as-child>
        <router-link
          v-if="to"
          v-bind="$attrs"
          :to="to"
          :aria-label="title"
          :aria-describedby="undefined"
          class="icon-button h-8 w-8"
        >
          <slot> <Icon v-if="icon" :name="icon" /> </slot>
        </router-link>
        <a
          v-else-if="href"
          v-bind="$attrs"
          :href="href"
          :aria-label="title"
          :aria-describedby="undefined"
          class="icon-button"
          target="_blank"
          rel="noopener noreferrer"
        >
          <slot> <Icon v-if="icon" :name="icon" /> </slot>
        </a>
        <button
          v-else
          v-bind="$attrs"
          :disabled="disabled || isLoading"
          :aria-busy="isLoading"
          class="icon-button"
          type="button"
          :title="disabled || isLoading ? title : undefined"
          :aria-label="title"
          :aria-describedby="undefined"
        >
          <slot> <Icon v-if="icon" :name="icon" /> </slot>
          <div v-if="isLoading" class="absolute bottom-0 left-0 right-0 top-0 flex items-center justify-center">
            <Icon name="loading" class="animate-spin" />
          </div>
        </button>
      </TooltipTrigger>
      <TooltipContent side="bottom">{{ title }}</TooltipContent>
    </Tooltip>
  </TooltipProvider>
</template>

<script lang="ts" setup>
import type { RouteLocationRaw } from 'vue-router';

import Icon from '~/components/atomic/Icon.vue';
import type { IconNames } from '~/components/atomic/Icon.types';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';

defineOptions({ inheritAttrs: false });

defineProps<{
  icon?: IconNames;
  disabled?: boolean;
  to?: RouteLocationRaw;
  isLoading?: boolean;
  title?: string;
  href?: string;
}>();

const TOOLTIP_DELAY_MS = 300;
</script>

<style scoped>
.icon-button {
  min-width: 2rem;
  min-height: 2rem;
  position: relative;
  display: flex;
  cursor: pointer;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border-radius: 0.375rem;
  background-color: transparent;
  padding-left: 0.25rem;
  padding-right: 0.25rem;
  padding-top: 0.25rem;
  padding-bottom: 0.25rem;
  transition-property: color, background-color, border-color, text-decoration-color, fill, stroke;
  transition-duration: 100ms;
}

@media (pointer: coarse) {
  .icon-button {
    min-width: 40px;
    min-height: 40px;
  }
}

.icon-button:hover {
  background-color: rgba(0, 0, 0, 0.1);
}

.dark .icon-button:hover {
  background-color: rgba(255, 255, 255, 0.05);
}

.icon-button:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}
</style>
