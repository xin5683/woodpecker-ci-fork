import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import FormSaveBar from './FormSaveBar.vue';

function mountBar(props: Record<string, unknown>) {
  return mount(FormSaveBar, {
    props: { dirty: false, ...props },
    slots: { default: '<button data-testid="save">Save</button>' },
    global: { mocks: { $t: (key: string) => key } },
  });
}

describe('form save bar', () => {
  it('stays out of the way until something changes', () => {
    expect(mountBar({ hideWhenClean: true }).find('[data-testid="save"]').exists()).toBe(false);
    expect(mountBar({ hideWhenClean: true, dirty: true }).find('[data-testid="save"]').exists()).toBe(true);
  });

  it('keeps its controls for a form that also needs them when clean', () => {
    expect(mountBar({}).find('[data-testid="save"]').exists()).toBe(true);
  });

  it('offers discard only with changes to discard', async () => {
    expect(mountBar({ canDiscard: true }).find('[data-testid="form-discard"]').exists()).toBe(false);
    const dirty = mountBar({ canDiscard: true, dirty: true });
    await dirty.get('[data-testid="form-discard"]').trigger('click');
    expect(dirty.emitted('discard')).toHaveLength(1);
  });

  it('confirms a save after the controls have gone, in a region that was already mounted', async () => {
    const wrapper = mountBar({ hideWhenClean: true, savedCount: 0 });
    const region = wrapper.get('[role="status"]');
    await wrapper.setProps({ savedCount: 1 });
    expect(region.text()).toContain('saved');
  });

  it('keeps the reason of a failed save in a region that was already mounted', async () => {
    const wrapper = mountBar({ dirty: true, hideWhenClean: true });
    const region = wrapper.get('[data-testid="form-save-error"]');
    expect(region.attributes('role')).toBe('alert');
    expect(region.text()).toBe('');

    await wrapper.setProps({ error: 'invalid schedule' });

    expect(wrapper.get('[data-testid="form-save-error"]').element).toBe(region.element);
    expect(region.text()).toBe('invalid schedule');
  });

  it('lets go of the failure once the form is back to what is stored', async () => {
    const wrapper = mountBar({ dirty: true, hideWhenClean: true, error: 'invalid schedule' });

    await wrapper.setProps({ dirty: false });

    expect(wrapper.get('[data-testid="form-save-error"]').text()).toBe('');
  });
});
