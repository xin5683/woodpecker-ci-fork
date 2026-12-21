import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';
import { createI18n } from 'vue-i18n';
import PipelineGraphWindow from '../PipelineGraphWindow.vue';
import en from '~/assets/locales/en.json';
import { ApiRequestError } from '~/lib/api/client';

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

const pipeline = ref<{ number: number } | undefined>(undefined);
const repo = ref<{ full_name: string } | undefined>(undefined);
const loadPipeline = vi.fn<() => Promise<void>>();
const loadRepo = vi.fn<() => Promise<void>>();

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
}));

vi.mock('~/store/pipelines', () => ({
  usePipelineStore: () => ({ getPipeline: () => pipeline, loadPipeline, sseConnectionId: 0 }),
}));

vi.mock('~/store/repos', () => ({
  useRepoStore: () => ({ getRepo: () => repo, loadRepo }),
}));

function mountWindow(plugin = i18n) {
  return mount(PipelineGraphWindow, {
    props: { repoId: '1', pipelineId: '7' },
    global: { plugins: [plugin], stubs: { PipelineGraphView: true } },
  });
}

describe('pipelineGraphWindow', () => {
  beforeEach(() => {
    pipeline.value = undefined;
    repo.value = undefined;
    loadPipeline.mockReset().mockResolvedValue();
    loadRepo.mockReset().mockResolvedValue();
    document.title = '';
  });

  it('shows an error instead of loading forever when the pipeline cannot be loaded', async () => {
    loadPipeline.mockRejectedValue(new ApiRequestError('not found', 404));
    const wrapper = mountWindow();
    await flushPromises();
    expect(wrapper.text()).toContain('This pipeline could not be loaded.');
    expect(wrapper.text()).not.toContain('Loading');
  });

  it('offers a retry for a failure that is not a missing pipeline', async () => {
    loadPipeline.mockRejectedValueOnce(new ApiRequestError('boom', 500));
    const wrapper = mountWindow();
    await flushPromises();
    expect(wrapper.find('[data-testid="error-state"]').exists()).toBe(true);

    await wrapper.find('[data-testid="error-state"] button').trigger('click');
    await flushPromises();
    expect(loadPipeline).toHaveBeenCalledTimes(2);
  });

  it('titles the window with the translated graph title', async () => {
    pipeline.value = { number: 7 };
    repo.value = { full_name: 'crowci/crow' };
    mountWindow();
    await flushPromises();
    expect(document.title).toBe('crowci/crow #7 graph');

    const graph = { ...en.repo.pipeline.graph, window_title: 'Graph of {repo} #{number}' };
    const de = { ...en, repo: { ...en.repo, pipeline: { ...en.repo.pipeline, graph } } };
    mountWindow(createI18n({ legacy: false, locale: 'en', messages: { en: de } }));
    await flushPromises();
    expect(document.title).toBe('Graph of crowci/crow #7');
  });
});
