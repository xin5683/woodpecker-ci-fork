import { onScopeDispose, reactive } from 'vue';
import { useI18n } from 'vue-i18n';

import useNotifications from '~/compositions/useNotifications';
import { announce } from '~/lib/announce';

const FEEDBACK_MS = 1500;

// Confirms an action on the control that ran it: `isActive` drives the icon swap for 1.5s
// and the message goes to screen readers. One helper can serve every row of a table by
// passing a key.
export function useActionFeedback() {
  const { t } = useI18n();
  const { notify } = useNotifications();
  const active = reactive(new Set<string>());
  const timers = new Map<string, ReturnType<typeof setTimeout>>();

  function isActive(key = '') {
    return active.has(key);
  }

  function flash(message: string, key = '') {
    clearTimeout(timers.get(key));
    active.add(key);
    timers.set(
      key,
      setTimeout(() => active.delete(key), FEEDBACK_MS),
    );
    announce(message);
  }

  // For a copy with no control left on screen to confirm it, such as a menu item.
  async function copyText(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      notify({ title: t('copy_failed'), type: 'error' });
      return false;
    }
  }

  async function copy(text: string, key = '') {
    if (await copyText(text)) {
      flash(t('copied'), key);
    }
  }

  onScopeDispose(() => timers.forEach((timer) => clearTimeout(timer)));

  return { isActive, flash, copy, copyText };
}
