import { h } from 'vue';

import TableSortButton from './TableSortButton.vue';

export { default as Table } from './Table.vue';
export { default as TableBody } from './TableBody.vue';
export { default as TableCaption } from './TableCaption.vue';
export { default as TableCell } from './TableCell.vue';
export { default as TableEmpty } from './TableEmpty.vue';
export { default as TableFooter } from './TableFooter.vue';
export { default as TableHead } from './TableHead.vue';
export { default as TableHeader } from './TableHeader.vue';
export { default as TableResizeHandle } from './TableResizeHandle.vue';
export { default as TableRow } from './TableRow.vue';
export { default as TableSortButton } from './TableSortButton.vue';
export { useTableSort } from './useTableSort';

// Shown while the header row is hovered, and always where there is no hover. The element
// is wider than the line so it stays easy to grab.
export const tableResizeHandleClass =
  "absolute right-0 top-0 z-10 h-full w-2 cursor-col-resize select-none touch-none opacity-0 transition-opacity after:absolute after:inset-y-2 after:right-0 after:w-px after:bg-border after:content-[''] hover:opacity-100 hover:after:bg-primary [tr:hover_&]:opacity-100 [@media(hover:none)]:opacity-100";

// The header of a TanStack column that sorts on click.
export function sortableHeader(
  column: { getIsSorted: () => false | 'asc' | 'desc'; toggleSorting: (desc?: boolean) => void },
  label: string,
) {
  return h(
    TableSortButton,
    { sorted: column.getIsSorted(), onClick: () => column.toggleSorting(column.getIsSorted() === 'asc') },
    () => label,
  );
}

// How a cell of a stacked table sits in the compact phone layout: selection, title, status
// and actions share the first line and the remaining columns flow below them. A hidden
// column repeats what the row already says, so a phone leaves it out.
export function stackedCellRole(
  columnId: string,
  titleColumn: string,
  { status, hidden }: { status?: string; hidden?: string[] } = {},
) {
  if (columnId === 'select') return 'leading';
  if (columnId === 'actions') return 'trailing';
  if (columnId === status) return 'status';
  if (hidden?.includes(columnId)) return 'hidden';
  return columnId === titleColumn ? 'title' : 'meta';
}
