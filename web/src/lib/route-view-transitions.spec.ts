import { afterEach, describe, expect, it, vi } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';

import { installRouteViewTransitions, pageKey, waitForContent } from './route-view-transitions';

const Page = { template: '<div />' };

function makeRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/agents', component: Page },
      {
        path: '/repos',
        component: Page,
        children: [
          { path: '', component: Page },
          {
            path: ':repoId',
            component: Page,
            children: [
              { path: '', component: Page },
              {
                path: 'pipeline/:pipelineId',
                component: Page,
                meta: { tabs: true },
                children: [
                  { path: ':stepId?', component: Page },
                  { path: 'graph', component: Page },
                ],
              },
            ],
          },
        ],
      },
    ],
  });
}

describe('pageKey', () => {
  const router = makeRouter();

  it('names a page by its deepest route and parameters', () => {
    expect(pageKey(router.resolve('/repos'))).toBe('/repos');
    expect(pageKey(router.resolve('/repos/3'))).toBe('/repos/3');
    expect(pageKey(router.resolve('/repos/3'))).not.toBe(pageKey(router.resolve('/repos/5')));
  });

  it('keeps the tabs and steps of a tabbed page on one page', () => {
    const page = pageKey(router.resolve('/repos/3/pipeline/7'));
    expect(page).toBe('/repos/3/pipeline/7');
    expect(pageKey(router.resolve('/repos/3/pipeline/7/12'))).toBe(page);
    expect(pageKey(router.resolve('/repos/3/pipeline/7/graph'))).toBe(page);
    expect(pageKey(router.resolve('/repos/3/pipeline/8'))).not.toBe(page);
  });
});

describe('waitForContent', () => {
  afterEach(() => {
    document.body.innerHTML = '';
    vi.useRealTimers();
  });

  it('resolves once the page shows no skeleton', async () => {
    document.body.innerHTML = '<main id="main-content"><div data-slot="skeleton"></div></main>';
    const settled = vi.fn();
    const waiting = waitForContent(10_000).finally(settled);
    await Promise.resolve();
    expect(settled).not.toHaveBeenCalled();

    document.querySelector('[data-slot="skeleton"]')?.remove();
    await waiting;
    expect(settled).toHaveBeenCalledOnce();
  });

  it('gives up after the time limit', async () => {
    vi.useFakeTimers();
    document.body.innerHTML = '<main id="main-content"><div data-slot="skeleton"></div></main>';
    const waiting = waitForContent(300);
    vi.advanceTimersByTime(300);
    await expect(waiting).resolves.toBeUndefined();
  });
});

describe('installRouteViewTransitions', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(document, 'startViewTransition');
  });

  async function navigateAll(paths: string[]) {
    const startViewTransition = vi.fn(async (update: () => Promise<void>) => {
      await update();
    });
    Object.defineProperty(document, 'startViewTransition', { value: startViewTransition, configurable: true });
    vi.stubGlobal('matchMedia', () => ({ matches: false }));

    const router = makeRouter();
    installRouteViewTransitions(router);
    for (const path of paths) {
      await router.push(path);
    }
    return startViewTransition;
  }

  it('cross-fades between pages but not on the first load', async () => {
    const startViewTransition = await navigateAll(['/repos', '/repos/3', '/agents']);
    expect(startViewTransition).toHaveBeenCalledTimes(2);
  });

  it('leaves tabs and steps of one page alone', async () => {
    const startViewTransition = await navigateAll([
      '/repos/3/pipeline/7',
      '/repos/3/pipeline/7/12',
      '/repos/3/pipeline/7/graph',
    ]);
    expect(startViewTransition).not.toHaveBeenCalled();
  });
});
