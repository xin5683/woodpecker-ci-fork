import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { RouteLocationNormalized, Router } from 'vue-router';

import { useRouteFocus } from './useRouteFocus';

type AfterEach = (to: RouteLocationNormalized, from: RouteLocationNormalized, failure?: unknown) => void;

function setup() {
  let hook: AfterEach = () => undefined;
  const router = {
    afterEach: (registered: AfterEach) => {
      hook = registered;
      return () => undefined;
    },
  } as unknown as Router;
  const { announcement } = useRouteFocus(router);
  const navigate = (to: string, from: string, failure?: unknown) =>
    hook(
      { path: to } as RouteLocationNormalized,
      { path: from, matched: from ? [{}] : [] } as unknown as RouteLocationNormalized,
      failure,
    );
  return { announcement, navigate };
}

function renderPage(html: string) {
  document.body.innerHTML = `<aside><a id="nav" href="#">Nav</a></aside><main id="main-content">${html}</main>`;
}

describe('useRouteFocus', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    document.title = 'Page | Crow';
    renderPage('<h1>Old</h1>');
  });

  afterEach(() => {
    vi.useRealTimers();
    document.body.innerHTML = '';
  });

  it('moves focus to the new page heading', () => {
    const { navigate, announcement } = setup();
    navigate('/next', '/old');
    renderPage('<h1 id="heading">New</h1>');
    vi.advanceTimersByTime(100);

    expect(document.activeElement?.id).toBe('heading');
    expect(announcement.value).toBe('');
  });

  it('moves focus out of the navigation that was used', () => {
    const { navigate } = setup();
    document.querySelector<HTMLElement>('#nav')?.focus();
    navigate('/next', '/old');
    document.querySelector('main')!.innerHTML = '<h1 id="heading">New</h1>';
    vi.advanceTimersByTime(100);

    expect(document.activeElement?.id).toBe('heading');
  });

  it('leaves a query change alone', () => {
    const { navigate, announcement } = setup();
    renderPage('<h1 id="heading">Page</h1><input id="filter" />');
    document.querySelector<HTMLElement>('#filter')?.focus();
    navigate('/same', '/same');
    vi.advanceTimersByTime(2000);

    expect(document.activeElement?.id).toBe('filter');
    expect(announcement.value).toBe('');
  });

  it('announces the page when the page holds focus, such as the log landing', () => {
    const { navigate, announcement } = setup();
    navigate('/next', '/old');
    renderPage('<h1>New</h1><div id="log" tabindex="-1"></div>');
    document.querySelector<HTMLElement>('#log')?.focus();
    vi.advanceTimersByTime(100);

    expect(document.activeElement?.id).toBe('log');
    expect(announcement.value).toBe('Page | Crow');
  });

  it('skips the first load and failed navigations', () => {
    const { navigate } = setup();
    navigate('/next', '');
    navigate('/next', '/old', new Error('aborted'));
    renderPage('<h1>New</h1>');
    vi.advanceTimersByTime(2000);

    expect(document.activeElement).toBe(document.body);
  });

  it('waits for an open dialog to close', () => {
    const { navigate } = setup();
    navigate('/next', '/old');
    renderPage('<h1 id="heading">New</h1><div role="dialog" data-state="open"></div>');
    vi.advanceTimersByTime(100);
    expect(document.activeElement).toBe(document.body);

    document.querySelector('[role="dialog"]')?.remove();
    vi.advanceTimersByTime(100);
    expect(document.activeElement?.id).toBe('heading');
  });

  it('drops a pending move when another navigation follows', () => {
    const { navigate } = setup();
    navigate('/one', '/old');
    navigate('/two', '/one');
    renderPage('<h1 id="heading">Two</h1>');
    vi.advanceTimersByTime(100);

    expect(document.activeElement?.id).toBe('heading');
  });
});
