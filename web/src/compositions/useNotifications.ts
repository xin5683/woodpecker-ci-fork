import { markRaw } from 'vue';
import type { ToastT } from 'vue-sonner';
import { toast } from 'vue-sonner';

import type { ToastAction, ToastVariant } from '~/components/ui/toast';
import { ToastAlert } from '~/components/ui/toast';

interface NotifyOptions {
  title: string;
  text?: string;
  type?: 'success' | 'error' | 'warning' | 'info';
  duration?: number;
  action?: ToastAction;
}

const DEFAULT_DURATION = 4000;
const TYPE_DURATIONS: Partial<Record<ToastVariant, number>> = { warning: 6000, error: 8000 };
const ACTION_DURATION = 10000;
const SAME_FAILURE_MS = 100;

let lastDetailedFailure = 0;

export const notify = ({ title, text, type, duration, action }: NotifyOptions) => {
  const variant: ToastVariant = type || 'default';

  // One failure can reach this twice, from the global API handler and from the caller's
  // own catch, under different titles. The toast already on screen has reported it.
  const reported =
    type === 'error' &&
    text !== undefined &&
    (toast.getToasts() as ToastT[]).some((t) => {
      const shown = t.componentProps as { variant?: ToastVariant; title?: string; description?: string } | undefined;
      return shown?.variant === 'error' && shown.description === text && shown.title !== title;
    });
  if (reported) {
    return;
  }

  // A caller's bare "it failed" arrives right behind the API handler's toast with the detail.
  if (type === 'error') {
    if (text === undefined && Date.now() - lastDetailedFailure < SAME_FAILURE_MS) {
      return;
    }
    if (text !== undefined) {
      lastDetailedFailure = Date.now();
    }
  }

  // The id is derived from the content, so a repeated notification bumps the counter
  // of the toast already on screen instead of stacking a copy on top of it.
  const id = `${variant}:${title}:${text ?? ''}`;
  const existing = toast.getToasts().find((t) => t.id === id) as ToastT | undefined;
  const shown = existing?.componentProps as { count: number } | undefined;
  const count = (shown?.count ?? 0) + 1;

  toast.custom(markRaw(ToastAlert), {
    id,
    componentProps: { variant, title, description: text, count, action },
    duration:
      duration === -1
        ? Infinity
        : (duration ?? (action ? ACTION_DURATION : (TYPE_DURATIONS[variant] ?? DEFAULT_DURATION))),
  });
};

export default () => ({ notify });
