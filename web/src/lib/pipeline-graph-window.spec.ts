import type { Router } from 'vue-router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { installOpenStepListener, openGraphWindow, openStepInOpener } from './pipeline-graph-window';

const target = { repoId: '3', pipelineId: '12', stepId: 7 };

function stubOpener(opener: unknown): void {
  vi.stubGlobal('opener', opener);
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('openStepInOpener', () => {
  it('returns false without an opener', () => {
    stubOpener(null);
    expect(openStepInOpener(target)).toBe(false);
  });

  it('returns false when the opener is closed', () => {
    const opener = { closed: true, postMessage: vi.fn(), focus: vi.fn() };
    stubOpener(opener);
    expect(openStepInOpener(target)).toBe(false);
    expect(opener.postMessage).not.toHaveBeenCalled();
  });

  it('posts the payload to the opener and focuses it', () => {
    const opener = { closed: false, postMessage: vi.fn(), focus: vi.fn() };
    stubOpener(opener);
    expect(openStepInOpener(target)).toBe(true);
    expect(opener.postMessage).toHaveBeenCalledWith({ type: 'crow:open-step', ...target }, window.location.origin);
    expect(opener.focus).toHaveBeenCalled();
  });
});

describe('openGraphWindow', () => {
  it('opens a per pipeline named popup', () => {
    const open = vi.fn();
    vi.stubGlobal('open', open);
    openGraphWindow('/repos/3/pipeline/12/graph/window', '3', '12');
    expect(open).toHaveBeenCalledWith(
      '/repos/3/pipeline/12/graph/window',
      'crow-pipeline-graph-3-12',
      'popup,width=1280,height=800',
    );
  });
});

describe('installOpenStepListener', () => {
  function setup() {
    const push = vi.fn();
    const remove = installOpenStepListener({ push } as unknown as Router);
    return { push, remove };
  }

  function post(data: unknown, origin = window.location.origin): void {
    window.dispatchEvent(new MessageEvent('message', { data, origin }));
  }

  it('ignores other origins and other message types', () => {
    const { push, remove } = setup();
    post({ type: 'crow:open-step', ...target }, 'https://evil.example');
    post({ type: 'something-else', ...target });
    post({ type: 'crow:open-step', repoId: 3, pipelineId: '12', stepId: 'x' });
    post(null);
    expect(push).not.toHaveBeenCalled();
    remove();
  });

  it('navigates to the step for a valid message and can be removed', () => {
    const { push, remove } = setup();
    post({ type: 'crow:open-step', ...target });
    expect(push).toHaveBeenCalledWith({
      name: 'repo-pipeline',
      params: { repoId: '3', pipelineId: '12', stepId: '7' },
    });
    remove();
    post({ type: 'crow:open-step', ...target });
    expect(push).toHaveBeenCalledTimes(1);
  });
});
