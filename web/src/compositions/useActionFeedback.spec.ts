import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent } from 'vue';

import { announce } from '~/lib/announce';

import { useActionFeedback } from './useActionFeedback';

const notify = vi.hoisted(() => vi.fn());

vi.mock('~/lib/announce', () => ({ announce: vi.fn() }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify }) }));

function mountHelper() {
  let feedback!: ReturnType<typeof useActionFeedback>;
  const wrapper = mount(
    defineComponent({
      setup() {
        feedback = useActionFeedback();
        return () => null;
      },
    }),
  );
  return { wrapper, feedback };
}

describe('useActionFeedback', () => {
  const writeText = vi.fn();

  beforeEach(() => {
    vi.useFakeTimers();
    notify.mockReset();
    vi.mocked(announce).mockReset();
    writeText.mockReset().mockResolvedValue(undefined);
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('confirms a copy on the control for 1.5s and tells screen readers', async () => {
    const { feedback } = mountHelper();

    await feedback.copy('secret-name');

    expect(writeText).toHaveBeenCalledWith('secret-name');
    expect(feedback.isActive()).toBe(true);
    expect(announce).toHaveBeenCalledWith('copied');
    expect(notify).not.toHaveBeenCalled();

    vi.advanceTimersByTime(1499);
    expect(feedback.isActive()).toBe(true);
    vi.advanceTimersByTime(1);
    expect(feedback.isActive()).toBe(false);
  });

  it('tracks the rows of a table apart', async () => {
    const { feedback } = mountHelper();

    await feedback.copy('a', 'a');

    expect(feedback.isActive('a')).toBe(true);
    expect(feedback.isActive('b')).toBe(false);
  });

  it('starts the 1.5s over when the same control is used again', async () => {
    const { feedback } = mountHelper();

    await feedback.copy('a');
    vi.advanceTimersByTime(1000);
    await feedback.copy('a');
    vi.advanceTimersByTime(1000);

    expect(feedback.isActive()).toBe(true);
  });

  it('reports a failed copy and does not confirm it', async () => {
    writeText.mockRejectedValue(new Error('denied'));
    const { feedback } = mountHelper();

    await feedback.copy('a');
    await flushPromises();

    expect(feedback.isActive()).toBe(false);
    expect(announce).not.toHaveBeenCalled();
    expect(notify).toHaveBeenCalledWith({ title: 'copy_failed', type: 'error' });
  });
});
