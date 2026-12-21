import { useEventListener } from '@vueuse/core';
import { ref } from 'vue';
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRouter } from 'vue-router';
import type { RouteLocationNormalized } from 'vue-router';

// Holds a dirty form open until the user confirms discarding it. Bind `confirmOpen` and
// `discard` to DiscardChangesDialog and route every dismissal through `requestClose`.
export function useDirtyGuard(isDirty: () => boolean, close: () => void) {
  const confirmOpen = ref(false);

  function requestClose() {
    if (isDirty()) {
      confirmOpen.value = true;
    } else {
      close();
    }
  }

  function discard() {
    confirmOpen.value = false;
    close();
  }

  return { confirmOpen, requestClose, discard };
}

// The same guard for a form that is a page: leaving the route is what closes it, and a
// tab close or reload gets the browser's own prompt. Bind the result to DiscardChangesDialog.
export function useRouteDirtyGuard(isDirty: () => boolean) {
  const router = useRouter();
  let target: RouteLocationNormalized | undefined;
  let leaving = false;

  const { confirmOpen, requestClose, discard } = useDirtyGuard(isDirty, () => {
    if (target === undefined) return;
    leaving = true;
    // A parameter-only move reuses this component, so the bypass covers one navigation only.
    void router.push(target.fullPath).finally(() => {
      leaving = false;
    });
  });

  function guardLeave(to: RouteLocationNormalized) {
    if (leaving || !isDirty()) return true;
    target = to;
    requestClose();
    return false;
  }

  onBeforeRouteLeave(guardLeave);
  onBeforeRouteUpdate((to, from) => to.path === from.path || guardLeave(to));

  useEventListener(window, 'beforeunload', (event: BeforeUnloadEvent) => {
    if (isDirty()) event.preventDefault();
  });

  return { confirmOpen, discard };
}
