import { DOMWrapper, enableAutoUnmount, flushPromises, mount } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, nextTick, ref } from 'vue';

import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogTitle } from '.';

function deferred() {
  let resolve!: () => void;
  let reject!: (error: Error) => void;
  const promise = new Promise<void>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

async function mountDialog(actionProps: Record<string, unknown>) {
  const open = ref(true);
  const props = ref(actionProps);
  mount(
    defineComponent({
      components: { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogTitle },
      setup: () => ({ open, props }),
      template: `
        <AlertDialog v-model:open="open">
          <AlertDialogContent>
            <AlertDialogTitle>Delete it?</AlertDialogTitle>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction v-bind="props">Delete</AlertDialogAction>
          </AlertDialogContent>
        </AlertDialog>`,
    }),
    { attachTo: document.body },
  );
  const confirm = () => new DOMWrapper(document.querySelector('[data-slot="alert-dialog-action"]') as HTMLElement);
  const cancel = () =>
    new DOMWrapper(
      [...document.querySelectorAll('button')].find((button) => button.textContent?.trim() === 'Cancel') as HTMLElement,
    );
  await flushPromises();
  return { open, props, confirm, cancel };
}

describe('alertDialogAction', () => {
  enableAutoUnmount(afterEach);

  it('stays open and busy until the action settles', async () => {
    const write = deferred();
    const { open, confirm, cancel } = await mountDialog({ action: () => write.promise });

    await confirm().trigger('click');
    expect(open.value).toBe(true);
    expect(confirm().attributes('aria-busy')).toBe('true');
    expect(confirm().attributes('disabled')).toBeDefined();
    expect(cancel().attributes('disabled')).toBeDefined();

    write.resolve();
    await flushPromises();
    expect(open.value).toBe(false);
  });

  it('stays open for another try when the action rejects', async () => {
    const action = vi.fn().mockRejectedValue(new Error('boom'));
    const { open, confirm, cancel } = await mountDialog({ action });

    await confirm().trigger('click');
    await flushPromises();

    expect(open.value).toBe(true);
    expect(confirm().attributes('disabled')).toBeUndefined();
    expect(cancel().attributes('disabled')).toBeUndefined();
  });

  it('stays open when the action reports a failure by resolving false', async () => {
    const { open, confirm } = await mountDialog({ action: vi.fn().mockResolvedValue(false) });

    await confirm().trigger('click');
    await flushPromises();

    expect(open.value).toBe(true);
    expect(confirm().attributes('disabled')).toBeUndefined();
  });

  it('ignores a second click while the action runs', async () => {
    const write = deferred();
    const action = vi.fn(() => write.promise);
    const { confirm } = await mountDialog({ action });

    await confirm().trigger('click');
    (confirm().element as HTMLButtonElement).disabled = false;
    await confirm().trigger('click');

    expect(action).toHaveBeenCalledOnce();
    write.resolve();
    await flushPromises();
  });

  it('follows a write the parent runs, closing when it stops loading', async () => {
    const { open, props, confirm } = await mountDialog({ loading: false });
    props.value = { loading: false, onClick: () => (props.value = { loading: true }) };
    await flushPromises();

    await confirm().trigger('click');
    await flushPromises();
    expect(open.value).toBe(true);
    expect(confirm().attributes('aria-busy')).toBe('true');

    props.value = { loading: false };
    await flushPromises();
    expect(open.value).toBe(false);
  });

  it('closes when the parent started nothing', async () => {
    const { open, confirm } = await mountDialog({ loading: false });

    await confirm().trigger('click');
    await flushPromises();

    expect(open.value).toBe(false);
  });

  it('holds Escape while the write runs', async () => {
    const write = deferred();
    const { open, confirm } = await mountDialog({ action: () => write.promise });

    await confirm().trigger('click');
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    await nextTick();
    expect(open.value).toBe(true);

    write.resolve();
    await flushPromises();
  });

  it('puts the initial focus on Cancel', async () => {
    const { cancel } = await mountDialog({ action: () => undefined });
    await flushPromises();

    expect(document.activeElement).toBe(cancel().element);
  });
});
