import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import SortMenu from './SortMenu.vue';

const options = [
  { value: 'status', text: 'Failing first' },
  { value: 'name', text: 'Name' },
];

function mountMenu(modelValue: string) {
  return mount(SortMenu, {
    props: { modelValue, options },
    attrs: { class: 'md:hidden' },
    global: { mocks: { $t: (key: string, params?: { value: string }) => `${key} ${params?.value ?? ''}` } },
  });
}

describe('sortMenu', () => {
  it('labels the button with the active order', () => {
    const button = mountMenu('status').get('[data-testid="sort-menu"]');
    expect(button.text()).toBe('Failing first');
    expect(button.attributes('aria-label')).toBe('sort_by Failing first');
  });

  it('follows the order it is given', () => {
    expect(mountMenu('name').get('[data-testid="sort-menu"]').text()).toBe('Name');
  });

  it('passes classes on to the button', () => {
    expect(mountMenu('name').get('[data-testid="sort-menu"]').classes()).toContain('md:hidden');
  });
});
