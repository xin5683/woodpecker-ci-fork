let lastMenuTrigger: HTMLElement | null = null;

// Dialogs opened from a menu item remember that item, which is gone by the time they
// close, so focus would fall back to the body. The menu's trigger is the place to return to.
function rememberMenuTrigger(event: Event) {
  const trigger = (event.target as Element | null)?.closest?.<HTMLElement>('[aria-haspopup="menu"]');
  if (trigger) lastMenuTrigger = trigger;
}

if (typeof document !== 'undefined') {
  document.addEventListener('pointerdown', rememberMenuTrigger, true);
  document.addEventListener('keydown', rememberMenuTrigger, true);
}

export function restoreMenuTriggerFocus() {
  setTimeout(() => {
    if (document.activeElement === document.body && lastMenuTrigger?.isConnected) {
      lastMenuTrigger.focus();
    }
  }, 0);
}
