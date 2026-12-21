import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import ListSkeleton from './ListSkeleton.vue';

describe('listSkeleton', () => {
  it('draws one row per requested row at the height of a table row', () => {
    const rows = mount(ListSkeleton, { props: { rows: 3 } }).findAll('[data-row]');
    expect(rows).toHaveLength(3);
    expect(rows[0].classes()).toContain('h-[43px]');
  });

  it('leaves out the column header for lists that have none', () => {
    expect(mount(ListSkeleton).find('.h-\\[35px\\]').exists()).toBe(true);
    expect(
      mount(ListSkeleton, { props: { header: false } })
        .find('.h-\\[35px\\]')
        .exists(),
    ).toBe(false);
  });
});
