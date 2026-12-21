import type { Router } from 'vue-router';

export const OPEN_STEP_MESSAGE = 'crow:open-step';

interface OpenStepTarget {
  repoId: string;
  pipelineId: string;
  stepId: number;
}

/** Opens (or reuses) the graph-only window for one pipeline. */
export function openGraphWindow(href: string, repoId: string, pipelineId: string): void {
  window.open(href, `crow-pipeline-graph-${repoId}-${pipelineId}`, 'popup,width=1280,height=800');
}

/** Asks the window that opened us to show a step. Returns false when there is nobody to ask. */
export function openStepInOpener(target: OpenStepTarget): boolean {
  const opener = window.opener as Window | null;
  if (!opener || opener.closed) {
    return false;
  }
  opener.postMessage({ type: OPEN_STEP_MESSAGE, ...target }, window.location.origin);
  opener.focus();
  return true;
}

/** Navigates this window to a step when the pop-out asks for it. Returns the remove function. */
export function installOpenStepListener(router: Router): () => void {
  const onMessage = (event: MessageEvent): void => {
    if (event.origin !== window.location.origin) {
      return;
    }
    const data = event.data as Partial<OpenStepTarget> & { type?: unknown };
    if (
      data === null ||
      typeof data !== 'object' ||
      data.type !== OPEN_STEP_MESSAGE ||
      typeof data.repoId !== 'string' ||
      typeof data.pipelineId !== 'string' ||
      typeof data.stepId !== 'number' ||
      !Number.isInteger(data.stepId)
    ) {
      return;
    }
    void router.push({
      name: 'repo-pipeline',
      params: { repoId: data.repoId, pipelineId: data.pipelineId, stepId: String(data.stepId) },
    });
  };
  window.addEventListener('message', onMessage);
  return () => window.removeEventListener('message', onMessage);
}
