import type { MaybeRefOrGetter } from 'vue';
import { computed, ref, shallowRef, toValue } from 'vue';

type SortValue = string | number | boolean | null | undefined;

/**
 * Header-click sorting for a table whose rows are all on the client: the first click on a
 * column sorts it ascending, the next reverses it. Rows without a value stay last.
 */
export function useTableSort<Row, Key extends string>(
  rows: MaybeRefOrGetter<Row[] | null | undefined>,
  columns: Record<Key, (row: Row) => SortValue>,
  initial?: { key: Key; desc?: boolean },
) {
  const key = shallowRef<Key | undefined>(initial?.key);
  const desc = ref(initial?.desc ?? false);

  function toggleSort(next: Key) {
    desc.value = key.value === next ? !desc.value : false;
    key.value = next;
  }

  function sortedBy(column: Key): false | 'asc' | 'desc' {
    if (key.value !== column) return false;
    return desc.value ? 'desc' : 'asc';
  }

  const sortedRows = computed(() => {
    const list = toValue(rows) ?? [];
    const active = key.value;
    if (active === undefined) return list;
    const value = columns[active as Key];
    return list.toSorted((a, b) => {
      const left = value(a);
      const right = value(b);
      if (left === right) return 0;
      if (left === null || left === undefined || left === '') return 1;
      if (right === null || right === undefined || right === '') return -1;
      const order =
        typeof left === 'string' && typeof right === 'string'
          ? left.localeCompare(right, undefined, { numeric: true, sensitivity: 'base' })
          : Number(left) - Number(right);
      return desc.value ? -order : order;
    });
  });

  return { sortedRows, sortedBy, toggleSort };
}
