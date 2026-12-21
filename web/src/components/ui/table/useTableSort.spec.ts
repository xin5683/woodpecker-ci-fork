import { describe, expect, it } from 'vitest';
import { ref } from 'vue';

import { useTableSort } from './useTableSort';

interface Row {
  name: string;
  size?: number;
}

const rows = ref<Row[]>([{ name: 'b2', size: 1 }, { name: 'B10' }, { name: 'a', size: 3 }]);

function names(list: Row[]) {
  return list.map((row) => row.name);
}

describe('useTableSort', () => {
  it('keeps the given order until a column is chosen', () => {
    const { sortedRows, sortedBy } = useTableSort<Row, 'name'>(rows, { name: (row) => row.name });
    expect(names(sortedRows.value)).toEqual(['b2', 'B10', 'a']);
    expect(sortedBy('name')).toBe(false);
  });

  it('sorts naturally, then reverses on the second click', () => {
    const { sortedRows, sortedBy, toggleSort } = useTableSort<Row, 'name'>(rows, { name: (row) => row.name });
    toggleSort('name');
    expect(names(sortedRows.value)).toEqual(['a', 'b2', 'B10']);
    expect(sortedBy('name')).toBe('asc');
    toggleSort('name');
    expect(names(sortedRows.value)).toEqual(['B10', 'b2', 'a']);
    expect(sortedBy('name')).toBe('desc');
  });

  it('starts a newly chosen column ascending and keeps rows without a value last', () => {
    const { sortedRows, toggleSort } = useTableSort<Row, 'name' | 'size'>(
      rows,
      { name: (row) => row.name, size: (row) => row.size },
      { key: 'name', desc: true },
    );
    toggleSort('size');
    expect(names(sortedRows.value)).toEqual(['b2', 'a', 'B10']);
    toggleSort('size');
    expect(names(sortedRows.value)).toEqual(['a', 'b2', 'B10']);
  });
});
