import { nextTick } from 'vue';
import type { RouteLocationNormalized, Router } from 'vue-router';

export function supportsViewTransitions(): boolean {
  return typeof document !== 'undefined' && typeof document.startViewTransition === 'function';
}

const PARAM_RE = /:(\w+)(?:\([^)]*\))?[?*+]?/g;

/**
 * The page a route shows. Routes marked `meta.tabs` hold the tabs of one page, so their
 * children, and parameters below them such as a selected step, stay the same page.
 */
export function pageKey(route: Pick<RouteLocationNormalized, 'matched' | 'params' | 'path'>): string {
  const tabs = route.matched.findIndex((record) => record.meta.tabs === true);
  const page = tabs === -1 ? route.matched.at(-1) : route.matched[tabs];
  if (page === undefined) {
    return route.path;
  }
  return page.path.replace(PARAM_RE, (_, name: string) => String(route.params[name] ?? ''));
}

/** How long a page change may hold the old page while the new one loads, before showing its skeleton */
export const CONTENT_WAIT_MS = 300;

const SKELETON_SELECTOR = '#main-content [data-slot="skeleton"]';

/** Resolve once the page shows no skeleton, or after `maxMs` */
export async function waitForContent(maxMs = CONTENT_WAIT_MS): Promise<void> {
  if (document.querySelector(SKELETON_SELECTOR) === null) {
    return;
  }
  const { promise, resolve } = Promise.withResolvers<void>();
  const observer = new MutationObserver(() => {
    if (document.querySelector(SKELETON_SELECTOR) === null) {
      resolve();
    }
  });
  observer.observe(document.body, { childList: true, subtree: true });
  const timer = setTimeout(resolve, maxMs);
  await promise;
  observer.disconnect();
  clearTimeout(timer);
}

function prefersReducedMotion(): boolean {
  return window.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true;
}

/**
 * Cross-fade between top-level pages with the browser's View Transitions API.
 *
 * Nested router-views swap pages without a transition, and App.vue's fade leaves a blank frame
 * between the old page and the new one. The browser
 * instead keeps a picture of the old page until the new one has loaded, for a short while, and
 * then cross-fades, so a quick load goes straight from the old page to the new content without
 * a skeleton in between. In-page navigation
 * (tabs, steps, filters) keeps its page mounted and is left alone.
 */
export function installRouteViewTransitions(router: Router): void {
  if (!supportsViewTransitions()) {
    return;
  }

  router.beforeResolve(async (to, from) => {
    if (from.matched.length === 0 || pageKey(to) === pageKey(from) || prefersReducedMotion()) {
      return;
    }

    // Resolves once the browser has taken its picture of the old page, so the router may swap it
    const { promise: captured, resolve: proceed } = Promise.withResolvers<void>();
    document.startViewTransition(async () => {
      const { promise: settled, resolve: settle } = Promise.withResolvers<void>();
      // The new page is in the DOM once the navigation has settled, whatever its outcome
      const removers = [router.afterEach(() => settle()), router.onError(() => settle())];
      proceed();
      await settled;
      for (const remove of removers) remove();
      await nextTick();
      await waitForContent();
    });
    await captured;
  });
}
