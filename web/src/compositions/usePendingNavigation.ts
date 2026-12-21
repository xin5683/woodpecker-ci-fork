import { useEventListener } from '@vueuse/core';
import { ref } from 'vue';

/**
 * Tracks a full-page navigation that leaves the app, such as the OAuth redirect to a forge.
 * The browser keeps showing the current page until the server answers, which can take a while
 * when the forge is slow, so the clicked control can show a spinner in the meantime.
 */
export default function usePendingNavigation<T = number>() {
  const pending = ref<T | null>(null);

  // Use as the click handler of the link; it ignores further clicks while a navigation is underway.
  function onClick(event: MouseEvent, key: T) {
    if (pending.value !== null) {
      event.preventDefault();
      return;
    }
    // A modified click opens a new tab and leaves this page as it is.
    if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || event.button !== 0) return;
    pending.value = key;
  }

  // Coming back through the back button restores the page from the back/forward cache with the old state.
  useEventListener(window, 'pageshow', (event: PageTransitionEvent) => {
    if (event.persisted) {
      pending.value = null;
    }
  });

  return { pending, onClick };
}
