<template>
  <section class="border-t pt-3 pointer-coarse:pt-1">
    <!-- A closed section stays mounted, so its fields keep validating and can report an error. -->
    <Collapsible v-if="collapsible" v-model:open="open" :unmount-on-hide="false">
      <CollapsibleTrigger
        class="group flex min-h-6 w-full items-center gap-2 rounded-sm text-left outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 pointer-coarse:min-h-[44px]"
      >
        <Icon
          name="chevron-down"
          class="size-3.5 shrink-0 text-muted-foreground transition-transform group-data-[state=closed]:-rotate-90"
        />
        <span :class="TITLE_CLASS">{{ title }}</span>
        <span v-if="!open && summary" class="ml-auto min-w-0 truncate text-xs text-muted-foreground">
          {{ summary }}
        </span>
      </CollapsibleTrigger>
      <CollapsibleContent>
        <div class="space-y-3 pt-3">
          <p v-if="description" class="text-xs text-muted-foreground">{{ description }}</p>
          <slot />
        </div>
      </CollapsibleContent>
    </Collapsible>
    <template v-else>
      <h3 class="flex min-h-6 items-center" :class="TITLE_CLASS">{{ title }}</h3>
      <div class="space-y-3 pt-3">
        <p v-if="description" class="text-xs text-muted-foreground">{{ description }}</p>
        <slot />
      </div>
    </template>
  </section>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '~/components/ui/collapsible';

defineProps<{
  title: string;
  description?: string;
  collapsible?: boolean;
  /** What the section holds, shown in place of its fields while it is closed. */
  summary?: string;
}>();

const open = defineModel<boolean>('open', { default: false });

const TITLE_CLASS = 'shrink-0 text-xs font-medium tracking-wide text-muted-foreground uppercase';
</script>
