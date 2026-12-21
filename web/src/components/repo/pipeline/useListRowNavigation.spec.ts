import { flushPromises, mount } from '@vue/test-utils';
import { defineComponent, ref } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import { useListRowNavigation } from './useListRowNavigation';

const Row = defineComponent({
  props: { rowKey: String },
  setup() {
    const row = ref<HTMLElement | null>(null);
    useListRowNavigation(row);
    return { row };
  },
  template:
    '<div ref="row" data-list-row :data-list-row-key="rowKey" tabindex="0"><a href="#pipeline" class="primary-link">Pipeline</a><button>Action</button></div>',
});

describe('list row navigation', () => {
  it('restores the last opened row after the list remounts', async () => {
    const scroll = vi.fn();
    let restore!: FrameRequestCallback;
    // eslint-disable-next-line promise/prefer-await-to-callbacks -- Capture the animation frame to run after mounting.
    const frame = vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
      restore = callback;
      return 1;
    });
    const host = mount(Row, { props: { rowKey: 'pipeline-7' }, attachTo: document.body });
    await flushPromises();
    await host.find('a').trigger('click');
    host.vm.$forceUpdate();
    await flushPromises();
    expect(frame).not.toHaveBeenCalled();
    host.unmount();
    // eslint-disable-next-line ts/unbound-method -- Preserve the browser implementation for cleanup.
    const original = HTMLElement.prototype.scrollIntoView;
    HTMLElement.prototype.scrollIntoView = scroll;
    const restored = mount(Row, { props: { rowKey: 'pipeline-7' }, attachTo: document.body });
    restore(0);
    expect(document.activeElement).toBe(restored.element);
    expect(scroll).toHaveBeenCalledWith({ block: 'nearest' });
    restored.unmount();
    HTMLElement.prototype.scrollIntoView = original;
    frame.mockRestore();
  });

  it('opens the focused row actions to Tab, without repeating the row link', async () => {
    const host = mount(defineComponent({ components: { Row }, template: '<div><Row /><Row /></div>' }), {
      attachTo: document.body,
    });
    const [first, second] = host.findAllComponents(Row);
    await flushPromises();
    (first.element as HTMLElement).focus();
    await first.trigger('focusin');
    expect((first.find('button').element as HTMLButtonElement).tabIndex).toBe(0);
    expect((first.find('a').element as HTMLAnchorElement).tabIndex).toBe(-1);
    expect((second.find('button').element as HTMLButtonElement).tabIndex).toBe(-1);
    (first.element as HTMLElement).blur();
    await first.trigger('focusout');
    expect((first.find('button').element as HTMLButtonElement).tabIndex).toBe(-1);
    expect((first.element as HTMLElement).tabIndex).toBe(0);
    host.unmount();
  });

  it('provides one list Tab stop and keeps all controls available through arrows', async () => {
    const host = mount(defineComponent({ components: { Row }, template: '<div><Row /><Row /></div>' }), {
      attachTo: document.body,
    });
    const [first, second] = host.findAllComponents(Row);
    const visible = vi.spyOn(HTMLElement.prototype, 'getClientRects').mockReturnValue([{}] as unknown as DOMRectList);
    try {
      expect((first.find('a').element as HTMLAnchorElement).tabIndex).toBe(-1);
      expect((first.find('button').element as HTMLButtonElement).tabIndex).toBe(-1);
      expect((first.element as HTMLElement).tabIndex).toBe(0);
      expect((second.element as HTMLElement).tabIndex).toBe(-1);
      (first.element as HTMLElement).focus();
      await first.trigger('keydown', { key: 'j' });
      expect(document.activeElement).toBe(second.element);
      await second.find('a').trigger('keydown', { key: 'k' });
      expect(document.activeElement).toBe(first.element);
      await first.trigger('keydown', { key: 'ArrowRight' });
      expect(document.activeElement).toBe(first.find('a').element);
      await first.find('a').trigger('keydown', { key: 'ArrowRight' });
      expect(document.activeElement).toBe(first.find('button').element);
      await first.find('button').trigger('keydown', { key: 'Escape' });
      expect(document.activeElement).toBe(first.element);
      await first.find('a').trigger('keydown', { key: 'ArrowDown' });
      expect(document.activeElement).toBe(second.element);
      await second.find('a').trigger('keydown', { key: 'ArrowUp' });
      expect(document.activeElement).toBe(first.element);
      await first.trigger('keydown', { key: 'End' });
      expect(document.activeElement).toBe(second.element);
      await second.find('button').trigger('keydown', { key: 'Home' });
      expect(document.activeElement).toBe(first.element);
      const open = vi.fn();
      first.find('a').element.addEventListener('click', open);
      await first.trigger('keydown', { key: 'Enter' });
      expect(open).toHaveBeenCalledOnce();
    } finally {
      visible.mockRestore();
      host.unmount();
    }
  });
});
