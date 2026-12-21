<template>
  <div
    role="alert"
    data-testid="chunk-load-error"
    class="fixed inset-0 z-100 flex items-center justify-center bg-background p-6 text-foreground"
  >
    <div class="flex max-w-md flex-col items-center gap-3 text-center">
      <Icon name="ph:arrow-clockwise" class="size-8 text-muted-foreground" />
      <h1 class="text-lg font-medium">{{ t('chunk_load.title', 'Crow was updated or could not load this page') }}</h1>
      <p class="text-sm text-muted-foreground">
        {{ t('chunk_load.desc', 'Reload to get the current version. Nothing you saved is affected.') }}
      </p>
      <Button :disabled="reloading" @click="reload">
        <Icon v-if="reloading" name="spinner" class="size-4 animate-spin" />
        {{ t('chunk_load.reload', 'Reload') }}
      </Button>
      <details class="w-full text-xs text-muted-foreground">
        <summary class="inline-flex min-h-6 cursor-pointer items-center hover:text-foreground">
          {{ t('page_state.technical_details', 'Technical details') }}
        </summary>
        <code class="mt-1 block text-left font-mono wrap-anywhere whitespace-pre-wrap">{{ message }}</code>
      </details>
    </div>
  </div>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import { reloadAt } from '~/lib/chunk-load';

// The messages are a chunk too, so the text has to work when they did not load either.
const props = defineProps<{
  href: string;
  message: string;
}>();

const { t } = useI18n();
const reloading = ref(false);

function reload() {
  reloading.value = true;
  reloadAt(props.href);
}
</script>
