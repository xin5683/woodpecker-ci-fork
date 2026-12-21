import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, ref } from 'vue';

import type { Pipeline } from '~/lib/api/types';

import { usePipelineReruns } from './usePipelineReruns';

const rerunStep = vi.fn();
const rerunWorkflow = vi.fn();
const notify = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({ default: () => ({ rerunStep, rerunWorkflow }) }));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify }) }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

function mountComposable() {
  let reruns!: ReturnType<typeof usePipelineReruns>;
  mount(
    defineComponent({
      setup() {
        reruns = usePipelineReruns(ref({ number: 45 } as Pipeline));
        return () => null;
      },
    }),
    { global: { provide: { repo: ref({ id: 1 }) } } },
  );
  return reruns;
}

describe('usePipelineReruns', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('sends one request however many controls start the same step', async () => {
    let finish!: () => void;
    rerunStep.mockReturnValue(new Promise<void>((resolve) => (finish = resolve)));
    const first = mountComposable();
    const second = mountComposable();

    void first.rerunStep(4, 7);
    void first.rerunStep(4, 7);
    void second.rerunStep(4, 7);

    expect(rerunStep).toHaveBeenCalledTimes(1);
    expect(second.rerunningSteps.value[7]).toBe(true);

    finish();
    await flushPromises();
    expect(first.rerunningSteps.value[7]).toBe(false);
    expect(notify).toHaveBeenCalledTimes(1);
  });

  it('releases the guard after a failure and leaves reporting it to the API client', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    rerunWorkflow.mockRejectedValueOnce(new Error('boom')).mockResolvedValueOnce(undefined);
    const reruns = mountComposable();

    await reruns.rerunWorkflow(4);
    expect(reruns.rerunningWorkflows.value[4]).toBe(false);
    expect(notify).not.toHaveBeenCalled();

    await reruns.rerunWorkflow(4);
    expect(rerunWorkflow).toHaveBeenCalledTimes(2);
  });
});
