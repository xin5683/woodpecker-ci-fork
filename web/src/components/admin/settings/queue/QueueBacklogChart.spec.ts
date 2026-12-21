import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import QueueBacklogChart from './QueueBacklogChart.vue';

const getQueueHistory = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getQueueHistory }),
}));

vi.mock('~/compositions/useTheme', async () => {
  const { ref } = await import('vue');
  return { useTheme: () => ({ theme: ref('light') }) };
});

vi.mock('vue-chartjs', () => ({
  Line: { name: 'Line', props: ['data', 'options'], template: '<canvas />' },
}));

function history(...queued: (number | null)[]) {
  return { step: 900, points: queued.map((value, index) => ({ time: 1000 + index * 900, queued: value })) };
}

describe('queueBacklogChart', () => {
  const wrappers: { unmount: () => void }[] = [];

  async function mountChart() {
    const wrapper = mount(QueueBacklogChart, { global: { mocks: { $t: (key: string) => key } } });
    wrappers.push(wrapper);
    await flushPromises();
    return wrapper;
  }

  beforeEach(() => {
    vi.clearAllMocks();
    getQueueHistory.mockResolvedValue(history(0, 3, 7, 2));
  });

  afterEach(() => {
    wrappers.splice(0).forEach((wrapper) => wrapper.unmount());
  });

  it('asks for a day and draws what it gets', async () => {
    const wrapper = await mountChart();

    expect(getQueueHistory).toHaveBeenCalledWith(24, { silent: true });
    expect(wrapper.getComponent({ name: 'Line' }).props('data').datasets[0].data).toEqual([0, 3, 7, 2]);
  });

  it('asks again when the period changes', async () => {
    const wrapper = await mountChart();

    await wrapper.findAll('[aria-pressed]')[0].trigger('click');
    await flushPromises();

    expect(getQueueHistory).toHaveBeenLastCalledWith(6, { silent: true });
  });

  it('draws nothing when nothing was queued', async () => {
    getQueueHistory.mockResolvedValue(history(0, 0));
    const wrapper = await mountChart();

    expect(wrapper.findComponent({ name: 'Line' }).exists()).toBe(false);
    expect(wrapper.text()).toContain('admin.settings.queue.backlog.empty');
  });

  it('does not call a queue empty before anything was recorded', async () => {
    getQueueHistory.mockResolvedValue(history(null, null));
    const wrapper = await mountChart();

    expect(wrapper.findComponent({ name: 'Line' }).exists()).toBe(false);
    expect(wrapper.text()).toContain('admin.settings.queue.backlog.no_history');
  });

  it('leaves a gap where the server did not run', async () => {
    getQueueHistory.mockResolvedValue(history(2, null, 5));
    const wrapper = await mountChart();

    expect(wrapper.getComponent({ name: 'Line' }).props('data').datasets[0].data).toEqual([2, null, 5]);
    expect(wrapper.text()).toContain('admin.settings.queue.backlog.peak');
  });

  it('stays out of the way when the history cannot be loaded', async () => {
    getQueueHistory.mockRejectedValue(new Error('nope'));
    const wrapper = await mountChart();

    expect(wrapper.find('[data-testid="queue-backlog"]').exists()).toBe(false);
  });

  it('does not let a slow answer replace the period chosen after it', async () => {
    let answerSlowly: (value: ReturnType<typeof history>) => void = () => {};
    const wrapper = await mountChart();

    getQueueHistory.mockImplementationOnce(async () => new Promise((resolve) => (answerSlowly = resolve)));
    getQueueHistory.mockResolvedValueOnce(history(9, 9));
    await wrapper.findAll('[aria-pressed]')[0].trigger('click');
    await wrapper.findAll('[aria-pressed]')[2].trigger('click');
    await flushPromises();
    answerSlowly(history(1, 1));
    await flushPromises();

    expect(wrapper.getComponent({ name: 'Line' }).props('data').datasets[0].data).toEqual([9, 9]);
  });
});
