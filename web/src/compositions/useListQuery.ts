import { ref, watch } from 'vue';
import type { Ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { LocationQuery, LocationQueryRaw } from 'vue-router';

export type ListQueryFilters = Record<string, Ref<string> | Ref<string[]>>;

/**
 * Keeps a list's filters in the URL of the named route, so a reload or shared link restores them.
 * Returns the list's last query, for links that lead back to the list from a page without it.
 */
export function useListQuery(routeName: string, filters: ListQueryFilters) {
  const route = useRoute();
  const router = useRouter();
  const entries = Object.entries(filters);
  const lastQuery = ref<LocationQueryRaw>({});

  function restore(query: LocationQuery) {
    for (const [key, filter] of entries) {
      const values = [query[key]].flat().filter((value): value is string => typeof value === 'string' && value !== '');
      if (Array.isArray(filter.value)) (filter as Ref<string[]>).value = values;
      else (filter as Ref<string>).value = values[0] ?? '';
    }
    lastQuery.value = Object.fromEntries(
      entries.filter(([key]) => query[key] !== undefined).map(([key]) => [key, query[key]]),
    );
  }

  watch(
    () => [route.name, route.query] as const,
    () => {
      if (route.name === routeName) restore(route.query);
    },
    { immediate: true },
  );

  watch(
    () => entries.map(([, filter]) => filter.value),
    () => {
      if (route.name !== routeName) return;
      const query: LocationQueryRaw = { ...route.query };
      for (const [key, filter] of entries) {
        delete query[key];
        if (filter.value.length > 0) query[key] = filter.value;
      }
      if (router.resolve({ query }).fullPath !== route.fullPath) void router.replace({ query });
    },
    { deep: true },
  );

  return lastQuery;
}
