import { mount } from '@vue/test-utils';
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { toast } from 'vue-sonner';

import { ToastAlert } from '~/components/ui/toast';
import type { ToastVariant } from '~/components/ui/toast';
import { activeToastCount, dismissAllToasts } from '~/lib/toast-stack';

import { notify } from './useNotifications';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

function shownToasts() {
  return toast.getToasts() as { id: string; componentProps: { count: number; title: string } }[];
}

// Dismissals reach subscribers on the next animation frame.
async function settle() {
  await vi.advanceTimersByTimeAsync(50);
}

beforeAll(() => {
  vi.useFakeTimers();
});

afterAll(() => {
  vi.useRealTimers();
});

describe('notify', () => {
  beforeEach(() => {
    // Advance past SAME_FAILURE_MS so a detailed error in an earlier test never
    // suppresses a bare error in the next test.
    vi.advanceTimersByTime(200);
  });

  afterEach(async () => {
    dismissAllToasts();
    await settle();
  });

  it('drops a bare failure right behind one that carries the detail', () => {
    notify({ title: 'Could not delete secret a', text: 'boom', type: 'error' });
    notify({ title: 'Delete failed', type: 'error' });

    expect(shownToasts().map((shown) => shown.componentProps.title)).toEqual(['Could not delete secret a']);
  });

  it('collapses identical notifications and counts them', () => {
    notify({ title: 'Error', text: 'nope', type: 'error' });
    notify({ title: 'Error', text: 'nope', type: 'error' });
    notify({ title: 'Error', text: 'nope', type: 'error' });

    expect(shownToasts()).toHaveLength(1);
    expect(shownToasts()[0].componentProps.count).toBe(3);
  });

  it('reports one failure once when two layers announce it under different titles', () => {
    notify({ title: 'Server error', text: 'database is down', type: 'error' });
    notify({ title: 'Error', text: 'database is down', type: 'error' });

    expect(shownToasts()).toHaveLength(1);
    expect(shownToasts()[0].componentProps.title).toBe('Server error');
  });

  it('runs a toast action and closes the toast', async () => {
    const onClick = vi.fn();
    const wrapper = mount(ToastAlert, {
      props: { title: 'Saved', action: { label: 'Undo', onClick } },
    });

    await wrapper.get('[data-slot="toast-action"]').trigger('click');

    expect(onClick).toHaveBeenCalledOnce();
    expect(wrapper.emitted('closeToast')).toHaveLength(1);
  });

  it.each([
    [{}, 4000],
    [{ type: 'success' }, 4000],
    [{ type: 'info' }, 4000],
    [{ type: 'warning' }, 6000],
    [{ type: 'error' }, 8000],
    [{ type: 'error', action: { label: 'Open', onClick: () => {} } }, 10000],
    [{ type: 'error', duration: 1500 }, 1500],
    [{ type: 'error', duration: -1 }, Infinity],
  ] as const)('keeps %o on screen for %d ms', (options, duration) => {
    const custom = vi.spyOn(toast, 'custom');

    notify({ title: 'Title', ...options });

    expect(custom.mock.calls.at(-1)?.[1]).toMatchObject({ duration });
    custom.mockRestore();
  });

  it('keeps different notifications apart', () => {
    notify({ title: 'Error', text: 'one', type: 'error' });
    notify({ title: 'Error', text: 'two', type: 'error' });
    notify({ title: 'Error', text: 'two', type: 'warning' });

    expect(shownToasts()).toHaveLength(3);
  });

  it('starts counting again after a dismissal', () => {
    notify({ title: 'Error', text: 'nope', type: 'error' });
    notify({ title: 'Error', text: 'nope', type: 'error' });
    dismissAllToasts();
    notify({ title: 'Error', text: 'nope', type: 'error' });

    expect(shownToasts()[0].componentProps.count).toBe(1);
  });
});

describe('toastAlert', () => {
  beforeEach(() => {
    vi.advanceTimersByTime(200);
  });

  afterEach(async () => {
    dismissAllToasts();
    await settle();
  });

  it('hides the counter and close all for a single toast', () => {
    const wrapper = mount(ToastAlert, { props: { title: 'Error', variant: 'error' } });

    expect(wrapper.find('[data-slot="toast-count"]').exists()).toBe(false);
    expect(wrapper.find('[data-slot="toast-close-all"]').exists()).toBe(false);
  });

  it('interrupts for errors only', () => {
    const role = (variant: ToastVariant) =>
      mount(ToastAlert, { props: { title: 'Title', variant } })
        .find('[data-slot="toast-alert"]')
        .attributes('role');

    expect(role('error')).toBe('alert');
    expect(role('warning')).toBe('status');
    expect(role('success')).toBe('status');
    expect(role('default')).toBe('status');
  });

  it('keeps a toast without detail to one line, with its action on that line', () => {
    const wrapper = mount(ToastAlert, {
      props: { title: 'Rerun started', variant: 'success', action: { label: 'Open', onClick: () => {} } },
    });

    const alert = wrapper.get('[data-slot="toast-alert"]');
    expect(alert.attributes('data-compact')).toBeDefined();
    expect(wrapper.find('[data-slot="toast-description"]').exists()).toBe(false);
    expect(alert.text()).toBe('Rerun startedOpen');
  });

  it('keeps the full card for a failure with detail', () => {
    const wrapper = mount(ToastAlert, { props: { title: 'Error', description: 'database is down', variant: 'error' } });

    const alert = wrapper.get('[data-slot="toast-alert"]');
    expect(alert.attributes('data-compact')).toBeUndefined();
    expect(wrapper.get('[data-slot="toast-description"]').text()).toContain('database is down');
  });

  it('shows the counter for a repeated toast', () => {
    const wrapper = mount(ToastAlert, { props: { title: 'Error', variant: 'error', count: 3 } });

    expect(wrapper.find('[data-slot="toast-count"]').text()).toBe('×3');
  });

  it('dismisses every toast from close all without closing itself first', async () => {
    notify({ title: 'Error', text: 'one', type: 'error' });
    notify({ title: 'Error', text: 'two', type: 'error' });
    await settle();
    expect(activeToastCount.value).toBe(2);

    const wrapper = mount(ToastAlert, { props: { title: 'Error', variant: 'error' } });
    await wrapper.find('[data-slot="toast-close-all"]').trigger('click');
    await settle();

    expect(activeToastCount.value).toBe(0);
    expect(wrapper.emitted('closeToast')).toBeUndefined();
  });
});
