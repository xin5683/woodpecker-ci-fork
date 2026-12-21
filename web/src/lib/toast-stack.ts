import { computed } from 'vue';
import { toast, useVueSonner } from 'vue-sonner';

// A single subscription for the whole app: useVueSonner only sees toasts raised after
// it is called, so a toast calling it would miss the ones already on screen.
const { activeToasts } = useVueSonner();

export const activeToastCount = computed(() => activeToasts.value.length);

// vue-sonner's argument-less toast.dismiss() does not mark toasts as dismissed, so
// getToasts() would keep reporting them and a repeated error would resume the old count.
export function dismissAllToasts() {
  toast.getToasts().forEach(({ id }) => toast.dismiss(id));
}

const READ_FAILURE_DELAY_MS = 250;
const pendingReadFailures = new Set<ReturnType<typeof setTimeout>>();
let shownErrorStates = 0;

// A view that renders its own error state explains the failure better than a toast
// can, so a failed read only raises one if no such state shows up right after it.
export function notifyReadFailure(show: () => void) {
  if (shownErrorStates > 0) return;
  const timer = setTimeout(() => {
    pendingReadFailures.delete(timer);
    show();
  }, READ_FAILURE_DELAY_MS);
  pendingReadFailures.add(timer);
}

export function registerErrorState() {
  shownErrorStates += 1;
  pendingReadFailures.forEach(clearTimeout);
  pendingReadFailures.clear();
  return () => {
    shownErrorStates -= 1;
  };
}
