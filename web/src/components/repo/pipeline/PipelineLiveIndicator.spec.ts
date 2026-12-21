import { mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { reactive } from 'vue';

import PipelineLiveIndicator from './PipelineLiveIndicator.vue';

const store = reactive({ sseLost: false });

vi.mock('~/store/pipelines', () => ({ usePipelineStore: () => store }));

function mountIndicator() {
  return mount(PipelineLiveIndicator, {
    global: { mocks: { $t: (key: string) => key }, stubs: { Icon: true } },
  });
}

const indicator = '[data-testid="live-updates-paused"]';

describe('pipelineLiveIndicator', () => {
  beforeEach(() => {
    store.sseLost = false;
  });

  it('says nothing while the stream is up', () => {
    expect(mountIndicator().find(indicator).exists()).toBe(false);
  });

  it('appears when the stream is lost and leaves when it returns', async () => {
    const wrapper = mountIndicator();

    store.sseLost = true;
    await wrapper.vm.$nextTick();
    expect(wrapper.find(indicator).text()).toContain('repo.pipeline.live_paused');

    store.sseLost = false;
    await wrapper.vm.$nextTick();
    expect(wrapper.find(indicator).exists()).toBe(false);
  });

  it('keeps its live region mounted so the change is announced', () => {
    expect(mountIndicator().find('[role="status"]').exists()).toBe(true);
  });
});
