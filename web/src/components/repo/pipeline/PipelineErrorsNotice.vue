<template>
  <div
    role="alert"
    class="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-md border border-border border-l-2 border-l-status-failure bg-[var(--tint-failure)] px-4 py-3"
  >
    <Icon name="status-error" weight="fill" size="1.25rem" class="shrink-0 text-status-failure" />
    <div class="min-w-0 flex-1 basis-64">
      <p class="font-semibold text-foreground">
        {{ $t('repo.pipeline.errors_notice_title', { count: errors.length }, errors.length) }}
      </p>
      <p v-if="errors[0]" class="mt-0.5 line-clamp-2 text-sm text-muted-foreground" :title="errors[0].message">
        {{ errors[0].message }}
      </p>
    </div>
    <Button variant="outline" size="sm" as-child>
      <router-link :to="{ name: 'repo-pipeline-errors' }">{{ $t('repo.pipeline.show_errors') }}</router-link>
    </Button>
  </div>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import type { PipelineError } from '~/lib/api/types';

defineProps<{
  /** Blocking errors of the pipeline, warnings left out */
  errors: PipelineError[];
}>();
</script>
