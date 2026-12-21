import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent } from 'vue';

import { useDirtyGuard, useRouteDirtyGuard } from './useDirtyGuard';

const routerMock = vi.hoisted(() => ({
  useRouter: vi.fn(),
  leave: vi.fn(),
  update: vi.fn(),
}));

vi.mock('vue-router', () => ({
  useRouter: routerMock.useRouter,
  onBeforeRouteLeave: routerMock.leave,
  onBeforeRouteUpdate: routerMock.update,
}));

describe('useDirtyGuard', () => {
  it('closes a clean form straight away', () => {
    const close = vi.fn();
    const { confirmOpen, requestClose } = useDirtyGuard(() => false, close);

    requestClose();

    expect(close).toHaveBeenCalledOnce();
    expect(confirmOpen.value).toBe(false);
  });

  it('holds a dirty form open until the user discards it', () => {
    const close = vi.fn();
    const { confirmOpen, requestClose, discard } = useDirtyGuard(() => true, close);

    requestClose();
    expect(close).not.toHaveBeenCalled();
    expect(confirmOpen.value).toBe(true);

    discard();
    expect(close).toHaveBeenCalledOnce();
    expect(confirmOpen.value).toBe(false);
  });
});

describe('useRouteDirtyGuard', () => {
  enableAutoUnmount(afterEach);

  function mountGuarded(dirty: { value: boolean }) {
    const push = vi.fn(async () => Promise.resolve());
    routerMock.useRouter.mockReturnValue({ push });
    const wrapper = mount(
      defineComponent({
        setup() {
          return useRouteDirtyGuard(() => dirty.value);
        },
        template: '<div />',
      }),
    );
    return { push, wrapper };
  }

  beforeEach(() => {
    routerMock.leave.mockReset();
    routerMock.update.mockReset();
  });

  it('lets a clean page leave', () => {
    mountGuarded({ value: false });
    expect(routerMock.leave.mock.calls[0][0]({ fullPath: '/next' })).toBe(true);
  });

  it('holds a dirty page and goes on to the target once discarded', () => {
    const { push, wrapper } = mountGuarded({ value: true });
    const leave = routerMock.leave.mock.calls[0][0];

    expect(leave({ fullPath: '/next' })).toBe(false);
    const state = wrapper.vm as unknown as { confirmOpen: boolean; discard: () => void };
    expect(state.confirmOpen).toBe(true);
    expect(push).not.toHaveBeenCalled();

    state.discard();
    expect(push).toHaveBeenCalledWith('/next');
    expect(leave({ fullPath: '/next' })).toBe(true);
  });

  it('guards again after a discarded move that reused the component', async () => {
    const { wrapper } = mountGuarded({ value: true });
    const leave = routerMock.leave.mock.calls[0][0];
    const state = wrapper.vm as unknown as { discard: () => void };

    leave({ fullPath: '/repos/2/settings' });
    state.discard();
    await flushPromises();

    expect(leave({ fullPath: '/elsewhere' })).toBe(false);
  });

  it('holds a change of route params but not of the query', () => {
    mountGuarded({ value: true });
    const update = routerMock.update.mock.calls[0][0];

    expect(update({ path: '/repos/1', fullPath: '/repos/1?a=1' }, { path: '/repos/1' })).toBe(true);
    expect(update({ path: '/repos/2', fullPath: '/repos/2' }, { path: '/repos/1' })).toBe(false);
  });

  it('asks the browser before closing the tab with unsaved changes', () => {
    const dirty = { value: true };
    mountGuarded(dirty);

    const unsaved = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(unsaved);
    expect(unsaved.defaultPrevented).toBe(true);

    dirty.value = false;
    const clean = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(clean);
    expect(clean.defaultPrevented).toBe(false);
  });
});
