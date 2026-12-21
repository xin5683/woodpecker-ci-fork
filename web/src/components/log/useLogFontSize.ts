import { useStorage } from '@vueuse/core';
import { computed } from 'vue';

export const LOG_FONT_SIZE_MIN = 11;
export const LOG_FONT_SIZE_MAX = 18;
const LOG_FONT_SIZE_DEFAULT = 12;

/** The log text size in pixels, remembered per browser like the other log-view settings. */
export function useLogFontSize() {
  const fontSize = useStorage('crow:log-text-size', LOG_FONT_SIZE_DEFAULT, undefined, { writeDefaults: false });

  const logTextStyle = computed(() => ({ fontSize: `${fontSize.value}px`, lineHeight: 1.5 }));

  return { fontSize, logTextStyle };
}
