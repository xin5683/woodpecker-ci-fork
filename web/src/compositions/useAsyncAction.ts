import { computed, ref } from 'vue';

export function useAsyncAction<T extends unknown[]>(
  action: (...a: T) => void | Promise<void>,
  onerror: ((error: any) => void) | undefined = undefined,
) {
  const isLoading = ref(false);
  const error = ref<unknown>();

  async function doSubmit(...a: T) {
    if (isLoading.value) {
      return false;
    }

    isLoading.value = true;
    error.value = undefined;
    let succeeded = true;
    try {
      await action(...a);
    } catch (caught) {
      succeeded = false;
      console.error(caught);
      error.value = caught;
      if (onerror) {
        onerror(caught);
      }
    }
    isLoading.value = false;
    return succeeded;
  }

  return {
    doSubmit,
    isLoading: computed(() => isLoading.value),
    error,
  };
}
