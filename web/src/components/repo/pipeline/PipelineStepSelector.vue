<!--
  The step list as a compact control, for widths where a permanent pane would take
  its room from the log. The full list, with everything it offers, opens in a drawer.
-->
<template>
  <Button
    variant="outline"
    size="sm"
    class="h-9 min-w-0 max-w-full justify-start"
    data-testid="step-selector"
    aria-haspopup="dialog"
    :aria-expanded="open"
    @click="open = true"
  >
    <PipelineStatusIcon v-if="step" :status="step.state" class="size-4 shrink-0" />
    <span v-if="workflow" class="min-w-0 truncate font-normal text-muted-foreground">{{ workflow.name }}</span>
    <Icon v-if="workflow" name="chevron-right" class="size-3.5 text-muted-foreground" />
    <span class="min-w-0 truncate">{{ step?.name ?? $t('repo.pipeline.all_steps') }}</span>
    <Icon name="chevron-down" class="size-4 text-muted-foreground" />
  </Button>

  <Sheet v-model:open="open">
    <SheetContent side="left" class="w-[min(26rem,85vw)] gap-2 p-3 sm:max-w-none" data-testid="step-selector-sheet">
      <SheetHeader class="p-0 pr-8">
        <SheetTitle>{{ $t('repo.pipeline.steps_sheet_title') }}</SheetTitle>
        <SheetDescription class="sr-only">{{ $t('repo.pipeline.select_step') }}</SheetDescription>
      </SheetHeader>
      <div class="min-h-0 flex-1">
        <PipelineStepList :selected-step-id="selectedStepId" :pipeline="pipeline" @update:selected-step-id="select" />
      </div>
    </SheetContent>
  </Sheet>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '~/components/ui/sheet';
import type { Pipeline } from '~/lib/api/types';
import { computed, ref } from 'vue';

import PipelineStatusIcon from './PipelineStatusIcon.vue';
import PipelineStepList from './PipelineStepList.vue';

const props = defineProps<{
  pipeline: Pipeline;
  selectedStepId: number | null;
}>();

const emit = defineEmits<{
  (event: 'update:selected-step-id', stepId: number): void;
}>();

const open = ref(false);

const workflow = computed(() =>
  props.pipeline.workflows?.find((candidate) => candidate.children?.some((s) => s.pid === props.selectedStepId)),
);
const step = computed(() => workflow.value?.children.find((s) => s.pid === props.selectedStepId));

function select(stepId: number) {
  emit('update:selected-step-id', stepId);
  open.value = false;
}
</script>
