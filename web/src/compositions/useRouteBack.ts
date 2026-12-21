import { toValue } from 'vue';
import type { MaybeRefOrGetter } from 'vue';
import { useRouter } from 'vue-router';
import type { RouteLocationRaw } from 'vue-router';

export function useRouteBack(to: MaybeRefOrGetter<RouteLocationRaw>) {
  const router = useRouter();

  return async () => {
    await router.replace(toValue(to));
  };
}
