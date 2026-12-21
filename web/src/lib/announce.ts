import { ref } from 'vue';

const ANNOUNCE_DELAY_MS = 50;

export const announcement = ref('');

let timer: ReturnType<typeof setTimeout> | undefined;

// Tells a screen reader what a toast used to say when the result is already on screen.
// The region is emptied first, because the same text set twice is not announced again.
export function announce(message: string) {
  clearTimeout(timer);
  announcement.value = '';
  timer = setTimeout(() => {
    announcement.value = message;
  }, ANNOUNCE_DELAY_MS);
}
