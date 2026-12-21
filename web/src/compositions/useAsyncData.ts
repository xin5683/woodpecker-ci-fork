import { onMounted, ref, shallowRef } from 'vue';

// useAsyncData tracks one request for a view, so the view can tell "still loading",
// "failed" and "loaded, but empty" apart. Only the latest call updates the state.
export function useAsyncData<T>(loader: () => Promise<T>, { immediate = true }: { immediate?: boolean } = {}) {
  const data = shallowRef<T>();
  const loading = ref(immediate);
  const error = ref<unknown>();
  let generation = 0;

  async function reload(): Promise<void> {
    generation += 1;
    const requestGeneration = generation;
    loading.value = true;
    error.value = undefined;
    try {
      const result = await loader();
      if (requestGeneration === generation) {
        data.value = result;
      }
    } catch (loadError) {
      if (requestGeneration === generation) {
        error.value = loadError;
      }
    } finally {
      if (requestGeneration === generation) {
        loading.value = false;
      }
    }
  }

  if (immediate) {
    onMounted(reload);
  }

  return { data, loading, error, reload };
}
