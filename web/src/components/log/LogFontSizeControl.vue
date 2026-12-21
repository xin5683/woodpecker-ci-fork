<!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
<template>
  <div class="inline-flex items-center gap-1" role="group" :aria-label="$t('repo.pipeline.actions.log_text_size')">
    <Button
      variant="ghost"
      size="icon-sm"
      class="pointer-coarse:size-[44px]"
      :aria-label="$t('repo.pipeline.actions.log_text_smaller')"
      :title="$t('repo.pipeline.actions.log_text_smaller')"
      :disabled="fontSize <= LOG_FONT_SIZE_MIN"
      @click="fontSize -= 1"
    >
      <span class="text-xs">A</span>
    </Button>
    <span class="min-w-8 text-center text-xs tabular-nums text-muted-foreground" aria-live="polite">{{
      fontSize
    }}</span>
    <Button
      variant="ghost"
      size="icon-sm"
      class="pointer-coarse:size-[44px]"
      :aria-label="$t('repo.pipeline.actions.log_text_larger')"
      :title="$t('repo.pipeline.actions.log_text_larger')"
      :disabled="fontSize >= LOG_FONT_SIZE_MAX"
      @click="fontSize += 1"
    >
      <span class="text-base">A</span>
    </Button>
  </div>
</template>

<script lang="ts" setup>
import { Button } from '~/components/ui/button';

import { LOG_FONT_SIZE_MAX, LOG_FONT_SIZE_MIN, useLogFontSize } from './useLogFontSize';

const { fontSize } = useLogFontSize();
</script>
