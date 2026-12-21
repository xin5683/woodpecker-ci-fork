<template>
  <div class="flex flex-col gap-2 md:flex-row md:items-center" data-testid="graph-toolbar">
    <div class="relative flex-1">
      <Icon
        name="ph:magnifying-glass"
        class="pointer-events-none absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
      />
      <input
        v-model="query"
        type="text"
        data-testid="graph-search"
        :placeholder="t('repo.pipeline.graph.search')"
        :aria-label="t('repo.pipeline.graph.search')"
        class="w-full rounded-md border border-input bg-background py-1.5 pl-8 pr-3 text-base focus:outline-none focus:ring-1 focus:ring-primary md:text-sm pointer-coarse:h-[44px]"
      />
    </div>
    <div class="flex items-center gap-1 md:gap-2">
      <Select v-model="workflow">
        <SelectTrigger
          size="sm"
          data-testid="graph-workflow"
          class="min-w-0 flex-1 md:w-48 md:flex-none pointer-coarse:h-[44px]!"
          :aria-label="t('repo.pipeline.filter.workflows')"
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="all">{{ t('repo.pipeline.filter.all_workflows') }}</SelectItem>
          <SelectItem v-for="block in blocks" :key="block.key" :value="block.key">{{ block.name }}</SelectItem>
        </SelectContent>
      </Select>
      <IconButton
        data-testid="graph-collapse-all"
        :class="TOOL_CLASS"
        :title="t('repo.pipeline.graph.collapse_all')"
        icon="ph:arrows-in-line-vertical"
        @click="emit('collapseAll')"
      />
      <IconButton
        data-testid="graph-expand-all"
        :class="TOOL_CLASS"
        :title="t('repo.pipeline.graph.expand_all')"
        icon="ph:arrows-out-line-vertical"
        @click="emit('expandAll')"
      />
      <IconButton
        v-if="isPhone"
        data-testid="graph-layout-toggle"
        :class="TOOL_CLASS"
        :title="layoutToggleLabel"
        :icon="graphOnPhone ? 'list' : 'tasks'"
        @click="graphOnPhone = !graphOnPhone"
      />
      <IconButton
        v-if="!popout"
        data-testid="graph-pop-out"
        :class="TOOL_CLASS"
        :title="t('repo.pipeline.graph.pop_out')"
        icon="ph:arrow-square-out"
        @click="emit('popOut')"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import Icon from '~/components/atomic/Icon.vue';
import IconButton from '~/components/atomic/IconButton.vue';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select';
import type { GraphFilter } from '~/lib/pipeline-graph-filter';
import type { GraphBlock } from '~/lib/pipeline-graph-model';

defineProps<{
  blocks: GraphBlock[];
  isPhone: boolean;
  popout?: boolean;
}>();

const emit = defineEmits<{
  collapseAll: [];
  expandAll: [];
  popOut: [];
}>();

const TOOL_CLASS = 'shrink-0 text-muted-foreground hover:text-foreground pointer-coarse:size-[44px]';

const query = defineModel<string>('query', { required: true });
const workflow = defineModel<GraphFilter['workflow']>('workflow', { required: true });
const graphOnPhone = defineModel<boolean>('graphOnPhone', { required: true });

const { t } = useI18n();

const layoutToggleLabel = computed(() =>
  graphOnPhone.value ? t('repo.pipeline.graph.show_as_list') : t('repo.pipeline.graph.show_as_graph'),
);
</script>
