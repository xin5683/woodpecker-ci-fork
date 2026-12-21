<template>
  <div class="grid items-start gap-6 xl:grid-cols-[minmax(0,52rem)_13rem]">
    <div class="grid min-w-0 gap-4"><slot /></div>
    <nav :aria-label="label" class="sticky top-4 max-xl:hidden" data-testid="settings-section-nav">
      <p class="px-3 pb-2 text-xs font-medium text-muted-foreground">{{ $t('settings_on_this_page') }}</p>
      <a
        v-for="item in items"
        :key="item.value"
        :href="`#settings-section-${item.value}`"
        :aria-current="item.value === current ? 'location' : undefined"
        class="flex items-center gap-1.5 border-l-2 px-3 py-1 text-sm transition-colors outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
        :class="
          item.value === current ? 'border-primary font-medium text-foreground' : 'border-border text-muted-foreground'
        "
        @click.prevent="select(item.value)"
      >
        {{ item.label }}
        <template v-if="item.invalid">
          <Icon name="alert" class="size-3.5! text-destructive" data-testid="section-invalid" />
          <span class="sr-only">{{ $t('settings_section_invalid') }}</span>
        </template>
        <template v-else-if="item.dirty">
          <span class="size-1.5 rounded-full bg-warning" data-testid="section-dirty" aria-hidden="true" />
          <span class="sr-only">{{ $t('unsaved_changes') }}</span>
        </template>
      </a>
    </nav>
  </div>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import Icon from '~/components/atomic/Icon.vue';

export interface SettingsSectionItem {
  value: string;
  label: string;
  dirty?: boolean;
  invalid?: boolean;
}

const props = defineProps<{
  modelValue: string;
  items: SettingsSectionItem[];
  label: string;
}>();

const emit = defineEmits<{
  'update:modelValue': [value: string];
}>();

// Every section is on the page, so the list marks the one in view rather than one that is open.
const current = ref(props.modelValue);

function sectionElement(value: string) {
  return document.querySelector<HTMLElement>(`[data-settings-section="${value}"]`);
}

async function reveal(value: string, behavior: 'auto' | 'smooth') {
  await nextTick();
  sectionElement(value)?.scrollIntoView?.({ block: 'start', behavior });
}

function select(value: string) {
  current.value = value;
  emit('update:modelValue', value);
  void reveal(value, 'smooth');
}

let observer: IntersectionObserver | undefined;

onMounted(() => {
  if (props.modelValue !== props.items[0]?.value) void reveal(props.modelValue, 'auto');
  if (typeof IntersectionObserver === 'undefined') return;
  observer = new IntersectionObserver(
    (entries) => {
      const visible = entries.filter((entry) => entry.isIntersecting);
      if (visible.length === 0) return;
      const top = visible.toSorted((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)[0];
      current.value = (top.target as HTMLElement).dataset.settingsSection ?? current.value;
    },
    { rootMargin: '0px 0px -60% 0px' },
  );
  for (const item of props.items) {
    const element = sectionElement(item.value);
    if (element) observer.observe(element);
  }
});

onBeforeUnmount(() => observer?.disconnect());

// A jump from outside, such as a save that found an invalid field, moves the page there.
watch(
  () => props.modelValue,
  (value) => {
    if (value === current.value) return;
    current.value = value;
    void reveal(value, 'smooth');
  },
);
</script>
