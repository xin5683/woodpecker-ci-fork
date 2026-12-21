import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import RowActions from './RowActions.vue';

function mountActions(props: Record<string, unknown>) {
  return mount(RowActions, {
    props: { name: 'atlas-labs', actions: [], ...props },
    global: {
      mocks: { $t: (key: string, values?: { name: string }) => (values ? `${key} ${values.name}` : key) },
      stubs: {
        DropdownMenu: { template: '<div><slot /></div>' },
        DropdownMenuTrigger: { template: '<div><slot /></div>' },
        DropdownMenuContent: { template: '<div><slot /></div>' },
        DropdownMenuItem: { template: '<button data-testid="menu-item"><slot /></button>' },
      },
    },
  });
}

describe('rowActions', () => {
  it('names the menu for the row', () => {
    const wrapper = mountActions({ actions: [{ label: 'Edit', icon: 'edit', onSelect: vi.fn() }] });

    expect(wrapper.get('[aria-label]').attributes('aria-label')).toBe('actions_for atlas-labs');
  });

  it('keeps the destructive action in the menu, not on the row', () => {
    const wrapper = mountActions({
      inline: { label: 'Run', icon: 'play-outline', onSelect: vi.fn() },
      actions: [{ label: 'Delete', icon: 'trash', destructive: true, onSelect: vi.fn() }],
    });

    expect(wrapper.get('button[title="Run"]').attributes('aria-label')).toBe('Run: atlas-labs');
    expect(wrapper.get('[data-testid="menu-item"]').text()).toBe('Delete');
  });

  it('runs the inline action', async () => {
    const onSelect = vi.fn();
    const wrapper = mountActions({ inline: { label: 'Run', icon: 'play-outline', onSelect } });

    await wrapper.get('button[title="Run"]').trigger('click');

    expect(onSelect).toHaveBeenCalledOnce();
  });

  it('has no menu without menu actions', () => {
    const wrapper = mountActions({ inline: { label: 'Run', icon: 'play-outline', onSelect: vi.fn() } });

    expect(wrapper.find('button[title="actions"]').exists()).toBe(false);
  });
});
