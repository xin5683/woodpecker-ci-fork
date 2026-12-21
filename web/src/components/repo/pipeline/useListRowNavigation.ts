import { useEventListener } from '@vueuse/core';
import { onMounted, onUpdated, onBeforeUnmount } from 'vue';
import type { Ref } from 'vue';

const CONTROL_SELECTOR = 'a[href], button:not(:disabled), summary, input:not(:disabled), [role="checkbox"]';
const registeredRows = new Set<HTMLElement>();
const openedRows = new Map<string, string>();

function listLocation() {
  return window.location.pathname + window.location.search;
}

function syncTabStops() {
  const parents = new Set([...registeredRows].map((element) => element.parentElement));
  for (const parent of parents) {
    const rows = [...registeredRows].filter((element) => element.parentElement === parent);
    const active = rows.find((element) => element.contains(document.activeElement));
    const entry = active ?? rows.find((element) => element.tabIndex === 0) ?? rows[0];
    for (const element of rows) {
      element.tabIndex = element === entry ? 0 : -1;
      for (const control of element.querySelectorAll<HTMLElement>(CONTROL_SELECTOR))
        control.tabIndex = element === active && !control.matches('.primary-link') ? 0 : -1;
    }
  }
}

export function useListRowNavigation(row: Ref<HTMLElement | null>) {
  const location = listLocation();
  const restoreKey = openedRows.get(location);
  let restoreFrame: number | undefined;

  function rememberRow(event: MouseEvent) {
    const link = (event.target as HTMLElement).closest('a[href]');
    if (link && row.value?.dataset.listRowKey !== undefined)
      openedRows.set(listLocation(), row.value.dataset.listRowKey);
  }
  function controls(): HTMLElement[] {
    return [...(row.value?.querySelectorAll<HTMLElement>(CONTROL_SELECTOR) ?? [])].filter(
      (element) => element.getClientRects().length > 0,
    );
  }
  function register() {
    if (row.value) registeredRows.add(row.value);
    syncTabStops();
    if (
      row.value?.dataset.listRowKey !== undefined &&
      row.value.dataset.listRowKey === restoreKey &&
      openedRows.get(location) === restoreKey &&
      restoreFrame === undefined
    ) {
      restoreFrame = requestAnimationFrame(() => {
        if (!row.value?.isConnected || listLocation() !== location) return;
        row.value.focus({ preventScroll: true });
        row.value.scrollIntoView({ block: 'nearest' });
        openedRows.delete(location);
        restoreFrame = undefined;
      });
    }
  }
  onMounted(register);
  onUpdated(register);
  onBeforeUnmount(() => {
    if (restoreFrame !== undefined) cancelAnimationFrame(restoreFrame);
    if (row.value) registeredRows.delete(row.value);
    syncTabStops();
  });
  useEventListener(row, ['focusin', 'focusout'], syncTabStops);
  useEventListener(row, 'click', rememberRow, { capture: true });
  useEventListener(window, 'keydown', (event: KeyboardEvent) => {
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    const target = event.target as HTMLElement;
    if (target.closest('[role="menu"], [role="dialog"], input, textarea, select, [contenteditable="true"]')) return;
    const rows = [...document.querySelectorAll<HTMLElement>('[data-list-row]')].filter(
      (element) => element.getClientRects().length > 0,
    );
    const current = target.closest<HTMLElement>('[data-list-row]');
    if (current !== row.value && (current || row.value !== rows[0])) return;
    if (event.key === 'j' || event.key === 'k' || (current && ['ArrowDown', 'ArrowUp'].includes(event.key))) {
      event.preventDefault();
      const forward = event.key === 'j' || event.key === 'ArrowDown';
      const index = current ? rows.indexOf(current) : forward ? -1 : rows.length;
      rows[Math.max(0, Math.min(rows.length - 1, index + (forward ? 1 : -1)))]?.focus();
    } else if (current && (event.key === 'Home' || event.key === 'End')) {
      event.preventDefault();
      (event.key === 'Home' ? rows[0] : rows.at(-1))?.focus();
    } else if (current && (event.key === 'ArrowRight' || event.key === 'ArrowLeft')) {
      event.preventDefault();
      const items = controls();
      const next = items.indexOf(target) + (event.key === 'ArrowRight' ? 1 : -1);
      if (next < 0 || next >= items.length) row.value?.focus();
      else items[next]?.focus();
    } else if (current && event.key === 'Escape') {
      event.preventDefault();
      row.value?.focus();
    } else if (target === row.value && event.key === 'Enter') {
      event.preventDefault();
      row.value?.querySelector<HTMLElement>('.primary-link')?.click();
    }
  });
}
