import { flushPromises, shallowMount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import { useAsyncData } from './useAsyncData';

function mountLoader<T>(loader: () => Promise<T>) {
  let state!: ReturnType<typeof useAsyncData<T>>;
  shallowMount({
    setup() {
      state = useAsyncData(loader);
      return {};
    },
    template: '<div />',
  });
  return state;
}

describe('useAsyncData', () => {
  it('counts as loading from the first render', async () => {
    const state = mountLoader(async () => 'value');
    expect(state.loading.value).toBe(true);

    await flushPromises();

    expect(state.loading.value).toBe(false);
    expect(state.data.value).toBe('value');
  });

  it('keeps a failure until the next attempt succeeds', async () => {
    let shouldFail = true;
    const state = mountLoader(async () => {
      if (shouldFail) throw new Error('boom');
      return 'value';
    });
    await flushPromises();

    expect(state.error.value).toBeInstanceOf(Error);
    expect(state.loading.value).toBe(false);

    shouldFail = false;
    await state.reload();

    expect(state.error.value).toBeUndefined();
    expect(state.data.value).toBe('value');
  });

  it('ignores a slower response from an earlier call', async () => {
    const pending: ((value: string) => void)[] = [];
    const state = mountLoader(async () => new Promise<string>((resolve) => pending.push(resolve)));
    await flushPromises();
    void state.reload();

    pending[1]('new');
    await flushPromises();
    pending[0]('old');
    await flushPromises();

    expect(state.data.value).toBe('new');
  });
});
