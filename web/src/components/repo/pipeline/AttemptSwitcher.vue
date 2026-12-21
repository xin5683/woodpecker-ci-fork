<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <button
        type="button"
        class="inline-flex shrink-0 items-center gap-0.5 rounded-sm px-1 text-xs whitespace-nowrap tabular-nums transition-colors hover:bg-accent pointer-coarse:min-h-10 pointer-coarse:px-2"
        :class="[isLatest ? 'text-muted-foreground' : 'font-medium text-status-warning', $attrs.class]"
        :data-attempt="current"
        @click.stop
      >
        {{ $t('repo.pipeline.attempt_of', { attempt: current, total: latest }) }}
        <Icon name="chevron-down" class="h-3 w-3" />
      </button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="start" class="min-w-40">
      <DropdownMenuItem
        v-for="run in newestFirst"
        :key="run.id"
        class="flex items-center gap-2 text-xs"
        :data-attempt="run.attempt"
        @click.stop="emit('select', run)"
      >
        <PipelineStatusIcon :status="run.state" class="h-3.5 w-3.5" />
        <span :class="{ 'font-medium': run.attempt === current }">{{
          $t('repo.pipeline.attempt_item', { attempt: run.attempt })
        }}</span>
        <span v-if="run.attempt === latest" class="ml-auto pl-3 text-muted-foreground">{{
          $t('repo.pipeline.attempt_latest')
        }}</span>
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>

<script lang="ts" setup generic="T extends Pick<PipelineWorkflow, 'id' | 'attempt' | 'state'>">
import { computed } from 'vue';

import Icon from '~/components/atomic/Icon.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import type { PipelineWorkflow } from '~/lib/api/types';

defineOptions({ inheritAttrs: false });

const props = defineProps<{
  current: number;
  attempts: T[];
}>();

const emit = defineEmits<{
  select: [attempt: T];
}>();

const newestFirst = computed(() => props.attempts.toSorted((a, b) => b.attempt - a.attempt));
const latest = computed(() => newestFirst.value[0]?.attempt ?? props.current);
const isLatest = computed(() => props.current === latest.value);
</script>
