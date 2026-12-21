import { mount } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import ListToolbar from './ListToolbar.vue';

const isPhone = ref(false);

vi.mock('@vueuse/core', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vueuse/core')>()),
  useMediaQuery: () => isPhone,
}));

const stubs = {
  Popover: { template: '<div><slot /></div>' },
  PopoverTrigger: { template: '<div><slot /></div>' },
  PopoverContent: { template: '<div data-testid="popover"><slot /></div>' },
  Sheet: { template: '<div><slot /></div>' },
  SheetTrigger: { template: '<div><slot /></div>' },
  SheetContent: { template: '<div data-testid="sheet"><slot /></div>' },
  SheetHeader: { template: '<div><slot /></div>' },
  SheetTitle: { template: '<div><slot /></div>' },
  SheetDescription: { template: '<div><slot /></div>' },
  SheetFooter: { template: '<div><slot /></div>' },
  SearchInput: { template: '<input data-testid="search" />' },
};

function mountToolbar(props: Record<string, unknown> = {}, slots: Record<string, string> = {}) {
  return mount(ListToolbar, {
    props: { search: '', ...props },
    slots: { filters: '<button data-testid="filter">Owner</button>', ...slots },
    global: { mocks: { $t: (key: string) => key }, stubs },
  });
}

describe('listToolbar', () => {
  afterEach(() => {
    isPhone.value = false;
  });

  it('uses the same filter control on a wide screen with a popover', () => {
    const wrapper = mountToolbar();

    expect(wrapper.find('[data-testid="filter"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="list-toolbar-filter"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="popover"]').exists()).toBe(true);
  });

  it('collapses filters into one control with a count on a phone', () => {
    isPhone.value = true;
    const wrapper = mountToolbar({ filterCount: 3 });

    expect(wrapper.get('[data-testid="list-toolbar-filter"]').text()).toContain('3');
    expect(wrapper.get('[data-testid="sheet"]').find('[data-testid="filter"]').exists()).toBe(true);
  });

  it('keeps desktop filters in one anchored control even with several active filters', () => {
    const wrapper = mountToolbar({ filterCount: 6 });
    expect(wrapper.get('[data-testid="list-toolbar-filter"]').text()).toContain('6');
    expect(wrapper.find('[data-testid="sheet"]').exists()).toBe(false);
  });

  it('shows the count in place of the icon, so the controls after it stay put', () => {
    const idle = mountToolbar().get('[data-testid="list-toolbar-filter"]');
    const active = mountToolbar({ filterCount: 2 }).get('[data-testid="list-toolbar-filter"]');
    expect(idle.classes()).toContain('px-2.5');
    expect(active.classes()).toContain('px-2.5');
    expect(active.text()).toMatch(/^2\s*filter$/);
  });

  it('names each active filter, and removing one reports which', async () => {
    const wrapper = mountToolbar({ chips: [{ id: 'branch', label: 'Branch: main' }] });
    const chips = wrapper.get('[data-testid="list-toolbar-chips"]');
    expect(chips.text()).toContain('Branch: main');
    await chips.find('button').trigger('click');
    expect(wrapper.emitted('removeChip')).toEqual([['branch']]);
  });

  it('offers to clear filters only while one is set', async () => {
    const idle = mountToolbar();
    expect(idle.text()).not.toContain('clear_filters');

    const active = mountToolbar({ filterCount: 1 });
    const clear = active.findAll('button').find((button) => button.text() === 'clear_filters');
    await clear?.trigger('click');

    expect(active.emitted('clearFilters')).toHaveLength(1);
  });

  it('has no filter control when the list has no filters', () => {
    isPhone.value = true;
    const wrapper = mount(ListToolbar, {
      props: { search: '' },
      global: { mocks: { $t: (key: string) => key }, stubs },
    });

    expect(wrapper.find('[data-testid="list-toolbar-filter"]').exists()).toBe(false);
  });

  it('turns its controls off together while the list could not be loaded', () => {
    const wrapper = mountToolbar({ disabled: true });

    expect(wrapper.find('fieldset').attributes('disabled')).toBeDefined();
    expect(wrapper.find('fieldset [data-testid="filter"]').exists()).toBe(true);
  });
});
