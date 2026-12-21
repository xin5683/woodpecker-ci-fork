import { ref } from 'vue';

const CHUNK_ERROR_REGEX =
  /dynamically imported module|importing a module script failed|unable to preload css|loading (?:css )?chunk/i;
const AUTO_RELOAD_KEY = 'crow:chunk-auto-reload';
const AUTO_RELOAD_INTERVAL_MS = 60_000;

// The page that could not be loaded. While set, the app shows the failure instead of
// its content, which stops at the splash screen or a blank page otherwise.
export const chunkLoadFailure = ref<{ href: string; message: string }>();

export function isChunkLoadError(error: unknown): boolean {
  return error instanceof Error && CHUNK_ERROR_REGEX.test(error.message);
}

// Reloading only helps once, because the server keeps answering a page that is truly
// broken the same way. The stamp survives the reload, and without storage there is no
// proof of an earlier attempt, so no automatic reload happens at all.
function claimAutoReload(): boolean {
  try {
    const last = Number(sessionStorage.getItem(AUTO_RELOAD_KEY) ?? 0);
    if (Date.now() - last < AUTO_RELOAD_INTERVAL_MS) return false;
    sessionStorage.setItem(AUTO_RELOAD_KEY, String(Date.now()));
    return true;
  } catch {
    return false;
  }
}

export function reloadAt(href: string) {
  // Assigning location.href would only scroll when the target differs by its hash.
  window.history.replaceState(null, '', href);
  window.location.reload();
}

export function handleChunkLoadError(error: Error, href: string, reload: (href: string) => void = reloadAt) {
  if (claimAutoReload()) {
    reload(href);
    return;
  }
  chunkLoadFailure.value = { href, message: error.message };
}
