<template>
  <div data-slot="table-container" class="relative w-full overflow-auto rounded-[inherit] bg-card">
    <table
      ref="tableElement"
      data-slot="table"
      :class="
        cn('w-full caption-bottom text-sm', { 'stacked-table': stacked, 'stacked-compact': compact }, props.class)
      "
    >
      <slot />
    </table>
  </div>
</template>

<script setup lang="ts">
import type { HTMLAttributes } from 'vue';
import { useMutationObserver } from '@vueuse/core';
import { onMounted, ref } from 'vue';
import { cn } from '~/lib/utils';

const props = defineProps<{
  class?: HTMLAttributes['class'];
  // Reflow the rows into labelled cards on a phone instead of scrolling sideways.
  stacked?: boolean;
  // Those cards lead with name and status and keep the rest to one line.
  compact?: boolean;
}>();

const tableElement = ref<HTMLTableElement>();

// A table that names no roles gets them from its columns: the first named column is the
// title, an unnamed column before it is the selection and one after it holds the actions.
function inferStackedRoles(cells: HTMLElement[]) {
  if (cells.some((cell) => cell.dataset.stacked)) return;
  const title = cells.findIndex((cell) => cell.dataset.label);
  if (title === -1) return;
  cells.forEach((cell, index) => {
    if (index === title) cell.dataset.stacked = 'title';
    else if (cell.dataset.label) cell.dataset.stacked = 'meta';
    else cell.dataset.stacked = index < title ? 'leading' : 'trailing';
  });
}

function labelCells() {
  const table = tableElement.value;
  if (!table) return;
  const headers = [...table.querySelectorAll('thead tr:first-child th')].map((cell) => cell.textContent?.trim() ?? '');
  table.querySelectorAll('tbody tr').forEach((row) => {
    const cells = [...row.children] as HTMLTableCellElement[];
    if (cells.some((cell) => cell.colSpan > 1)) return;
    cells.forEach((cell, index) => {
      cell.dataset.label = headers[index] ?? '';
    });
    inferStackedRoles(cells);
  });
}

if (props.stacked) {
  onMounted(labelCells);
  useMutationObserver(tableElement, labelCells, { childList: true, subtree: true });
}
</script>
