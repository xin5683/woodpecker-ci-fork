import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import SavedIndicator from './SavedIndicator.vue';

describe('saved indicator', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  function mountIndicator() {
    return mount(SavedIndicator, {
      props: { value: ['dark', 14] },
      global: { mocks: { $t: (key: string) => key } },
    });
  }

  it('stays quiet until a preference changes', () => {
    expect(mountIndicator().text()).toBe('');
  });

  it('confirms a change and then clears', async () => {
    const wrapper = mountIndicator();

    await wrapper.setProps({ value: ['light', 14] });
    await flushPromises();
    expect(wrapper.text()).toBe('saved');

    vi.advanceTimersByTime(2000);
    await flushPromises();
    expect(wrapper.text()).toBe('');
  });
});
