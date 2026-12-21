import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';

import IconButton from './IconButton.vue';

const tooltip = () => document.body.querySelector('[role="tooltip"]');

function mountButton(props: Record<string, unknown> = {}, attrs: Record<string, unknown> = {}) {
  return mount(IconButton, {
    attachTo: document.body,
    props: { title: 'Settings', icon: 'settings', ...props },
    attrs,
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  });
}

describe('iconButton', () => {
  afterEach(() => {
    vi.useRealTimers();
    document.body.innerHTML = '';
  });

  it('names the control for assistive tech without a native tooltip', () => {
    const button = mountButton().find('button');

    expect(button.attributes('aria-label')).toBe('Settings');
    expect(button.attributes('title')).toBeUndefined();
  });

  it.each([
    ['a link', { to: '/settings' }, 'a'],
    ['an external link', { href: 'https://example.com' }, 'a'],
  ])('names %s the same way', (_, props, tag) => {
    const link = mountButton(props).find(tag);

    expect(link.attributes('aria-label')).toBe('Settings');
    expect(link.attributes('title')).toBeUndefined();
  });

  it('shows the tooltip on keyboard focus', async () => {
    const wrapper = mountButton();
    const element = wrapper.find('button').element;
    vi.spyOn(element, 'matches').mockReturnValue(true);

    element.dispatchEvent(new FocusEvent('focus'));
    await flushPromises();

    expect(tooltip()?.textContent).toContain('Settings');
    wrapper.unmount();
  });

  it('keeps the tooltip out of the way for a touch', async () => {
    const wrapper = mountButton();

    await wrapper.find('button').trigger('pointermove', { pointerType: 'touch' });
    await flushPromises();

    expect(tooltip()).toBeNull();
    wrapper.unmount();
  });

  it('passes attributes and listeners to the control', async () => {
    const onClick = vi.fn();
    const wrapper = mountButton({}, { 'data-testid': 'x', class: 'extra', onClick });
    const button = wrapper.find('[data-testid="x"]');

    expect(button.element.tagName).toBe('BUTTON');
    expect(button.classes()).toContain('extra');
    await button.trigger('click');
    expect(onClick).toHaveBeenCalledOnce();
    wrapper.unmount();
  });

  it('falls back to the native tooltip while disabled, when it gets no pointer events', () => {
    const button = mountButton({ disabled: true }).find('button');

    expect(button.attributes('title')).toBe('Settings');
  });
});
