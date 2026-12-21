import { describe, expect, it } from 'vitest';
import { effectScope } from 'vue';

import usePendingNavigation from './usePendingNavigation';

function setup() {
  const scope = effectScope();
  const nav = scope.run(() => usePendingNavigation())!;
  return { nav, scope };
}

describe('usePendingNavigation', () => {
  it('marks the clicked key as pending and lets the navigation through', () => {
    const { nav, scope } = setup();
    const event = new MouseEvent('click', { button: 0, cancelable: true });
    nav.onClick(event, 3);
    expect(nav.pending.value).toBe(3);
    expect(event.defaultPrevented).toBe(false);
    scope.stop();
  });

  it('blocks further clicks while a navigation is pending', () => {
    const { nav, scope } = setup();
    nav.onClick(new MouseEvent('click', { button: 0 }), 3);
    const second = new MouseEvent('click', { button: 0, cancelable: true });
    nav.onClick(second, 4);
    expect(nav.pending.value).toBe(3);
    expect(second.defaultPrevented).toBe(true);
    scope.stop();
  });

  it('ignores clicks that open a new tab', () => {
    const { nav, scope } = setup();
    nav.onClick(new MouseEvent('click', { button: 0, ctrlKey: true }), 3);
    nav.onClick(new MouseEvent('click', { button: 0, metaKey: true }), 3);
    expect(nav.pending.value).toBeNull();
    scope.stop();
  });

  it('resets when the page comes back from the back/forward cache', () => {
    const { nav, scope } = setup();
    nav.onClick(new MouseEvent('click', { button: 0 }), 3);
    const event = new Event('pageshow');
    Object.defineProperty(event, 'persisted', { value: true });
    window.dispatchEvent(event);
    expect(nav.pending.value).toBeNull();
    scope.stop();
  });
});
