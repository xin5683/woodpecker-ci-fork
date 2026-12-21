<template>
  <button
    v-if="activeToastCount > 1"
    type="button"
    data-slot="toast-close-all"
    class="text-muted-foreground ml-auto shrink-0 text-xs leading-none underline-offset-2 hover:underline"
    @click.stop="dismissAllToasts"
  >
    {{ t('notify_close_all') }}
  </button>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n';

import { activeToastCount, dismissAllToasts } from '~/lib/toast-stack';

const { t } = useI18n();
</script>
