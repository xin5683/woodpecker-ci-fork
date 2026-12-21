import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import TableHead from './TableHead.vue';

function head(props: Record<string, unknown> = {}) {
  return mount(TableHead, { props, slots: { default: 'Name' } });
}

describe('TableHead', () => {
  it('leaves a plain column without a sort control', () => {
    const wrapper = head();
    expect(wrapper.find('button').exists()).toBe(false);
    expect(wrapper.attributes('aria-sort')).toBeUndefined();
  });

  it('announces a sortable column that is not sorted', () => {
    expect(head({ sortable: true }).attributes('aria-sort')).toBe('none');
  });

  it('announces the direction of the sorted column', () => {
    expect(head({ sortable: true, sorted: 'asc' }).attributes('aria-sort')).toBe('ascending');
    expect(head({ sortable: true, sorted: 'desc' }).attributes('aria-sort')).toBe('descending');
  });

  it('asks to sort when its header is clicked', async () => {
    const wrapper = head({ sortable: true });
    await wrapper.find('button').trigger('click');
    expect(wrapper.emitted('sort')).toHaveLength(1);
  });
});
