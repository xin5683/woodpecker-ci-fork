import { ref } from 'vue';
import type { Router } from 'vue-router';

const PAGE_HEADING_SELECTOR = '#main-content h1';
const MAIN_SELECTOR = '#main-content';
const MODAL_SELECTOR = '[role="dialog"], [role="alertdialog"]';

const POLL_MS = 50;
// Long enough for a lazy page to fetch and render, and for the page transition to finish.
const SETTLE_TIMEOUT_MS = 1500;
// The outgoing page keeps its h1 through the transition, so wait this long before settling for it.
const SAME_HEADING_MS = 250;

function pageHeading() {
  return document.querySelector<HTMLElement>(PAGE_HEADING_SELECTOR);
}

// Focus that stayed in the page belongs to the user or to the page itself: a tab they
// just pressed, or the place a view chose to land on.
function pageHoldsFocus() {
  const active = document.activeElement;
  return active !== null && active !== document.body && active.closest(MAIN_SELECTOR) !== null;
}

function focusHeading(heading: HTMLElement) {
  heading.tabIndex = -1;
  heading.focus({ preventScroll: true });
}

// Gives keyboard and screen reader users a new starting point after navigating. Focus
// moves to the page's h1, or, when the page holds focus already, the page is announced.
// A change of query or hash alone stays on the page, so a filter keeps its focus.
export function useRouteFocus(router: Router) {
  const announcement = ref('');
  let navigation = 0;

  function settle(heading: HTMLElement | null, id: number) {
    if (id !== navigation) return;
    if (heading !== null && !pageHoldsFocus()) {
      focusHeading(heading);
      return;
    }
    announcement.value = document.title;
  }

  // A modal hands focus back to its trigger as it goes away, so it has to be gone for a
  // beat before focus can be moved.
  function waitForPage(previousHeading: HTMLElement | null, id: number, started: number, modalSeen = false) {
    if (id !== navigation) return;
    const elapsed = Date.now() - started;
    const heading = pageHeading();
    const modalOpen = document.querySelector(MODAL_SELECTOR) !== null;
    const modalGone = !modalOpen && !modalSeen;
    const isNewHeading = heading !== null && heading !== previousHeading;
    const ready = modalGone && (isNewHeading || (heading !== null && elapsed >= SAME_HEADING_MS));

    if (ready) {
      settle(heading, id);
    } else if (elapsed < SETTLE_TIMEOUT_MS) {
      window.setTimeout(waitForPage, POLL_MS, previousHeading, id, started, modalOpen);
    } else if (modalGone) {
      settle(heading, id);
    }
  }

  return {
    announcement,
    stop: router.afterEach((to, from, failure) => {
      if (failure || from.matched.length === 0 || to.path === from.path) return;
      navigation += 1;
      announcement.value = '';
      waitForPage(pageHeading(), navigation, Date.now());
    }),
  };
}
