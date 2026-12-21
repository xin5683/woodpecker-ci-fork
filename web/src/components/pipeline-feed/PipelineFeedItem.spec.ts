import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';

import type { PipelineFeed } from '~/lib/api/types';
import { WebhookEvents } from '~/lib/api/types';

import PipelineFeedItem from './PipelineFeedItem.vue';

const loadRepoPermissions = vi.fn();
const cancelPipeline = vi.fn();
const isCanceling = ref(false);

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('~/compositions/useApiClient', () => ({ default: () => ({ cancelPipeline }) }));
vi.mock('~/compositions/useAsyncAction', () => ({
  useAsyncAction: (action: () => Promise<void>) => ({
    doSubmit: action,
    isLoading: action.toString().includes('cancelPipeline') ? isCanceling : ref(false),
  }),
}));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify: vi.fn() }) }));
vi.mock('~/compositions/usePipeline', () => ({
  default: () => ({
    startDate: ref(''),
    duration: ref(''),
    shortMessage: ref(''),
    message: ref(''),
    prettyRef: ref(''),
    created: ref(''),
  }),
}));
vi.mock('~/store/pipelines', () => ({ usePipelineStore: () => ({ loadPipelineFeed: vi.fn() }) }));
vi.mock('~/store/repos', () => ({
  useRepoStore: () => ({ getRepo: () => ref({ id: 7, owner: 'o', name: 'r' }), loadRepoPermissions }),
}));

const passthrough = defineComponent({
  setup:
    (_, { slots }) =>
    () =>
      h('div', slots.default?.()),
});

async function mountItem(status: string, overrides: Partial<PipelineFeed> = {}) {
  const wrapper = mount(PipelineFeedItem, {
    props: { pipeline: { repo_id: 7, number: 3, status, ...overrides } as unknown as PipelineFeed },
    global: {
      mocks: { $t: (key: string) => key },
      stubs: {
        InlineMarkdown: true,
        PipelineStatusIcon: true,
        TooltipProvider: passthrough,
        Tooltip: passthrough,
        TooltipTrigger: passthrough,
        TooltipContent: passthrough,
        Icon: defineComponent({ props: ['name'], template: '<i :data-icon="name" />' }),
        PipelineCancelDialog: defineComponent({
          props: ['open', 'pending', 'pipelineNumber'],
          emits: ['confirm'],
          template: `<div v-if="open" data-testid="cancel-dialog" :data-number="pipelineNumber" :data-pending="pending">
            <button data-testid="confirm" @click="$emit('confirm')" />
          </div>`,
        }),
      },
    },
  });
  await flushPromises();
  return wrapper;
}

const CANCEL = '[data-icon="ph:square"]';
const RESTART = '[data-icon="ph:arrow-clockwise"]';

describe('pipelineFeedItem deploys', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    loadRepoPermissions.mockResolvedValue(null);
  });

  it('names the target environment of a deploy', async () => {
    const wrapper = await mountItem('running', { event: WebhookEvents.Deploy, deploy_to: 'staging' });
    expect(wrapper.find('[data-testid="feed-item-env"]').text()).toBe('staging');
  });

  it('shows no target for other events', async () => {
    const wrapper = await mountItem('running', { event: WebhookEvents.Push });
    expect(wrapper.find('[data-testid="feed-item-env"]').exists()).toBe(false);
  });
});

describe('pipelineFeedItem permissions', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it.each([
    ['read-only', { pull: true, push: false, admin: false, synced: 0 }],
    ['a failed lookup', null],
  ])('hides cancel and restart for %s', async (_, permissions) => {
    loadRepoPermissions.mockResolvedValue(permissions);

    expect((await mountItem('running')).find(CANCEL).exists()).toBe(false);
    expect((await mountItem('success')).find(RESTART).exists()).toBe(false);
    expect(loadRepoPermissions).toHaveBeenCalledWith(7);
  });

  it('shows cancel and restart with push access', async () => {
    loadRepoPermissions.mockResolvedValue({ pull: true, push: true, admin: false, synced: 0 });

    expect((await mountItem('running')).find(CANCEL).exists()).toBe(true);
    expect((await mountItem('success')).find(RESTART).exists()).toBe(true);
  });

  describe('cancelling', () => {
    beforeEach(() => {
      loadRepoPermissions.mockResolvedValue({ pull: true, push: true, admin: false, synced: 0 });
      cancelPipeline.mockResolvedValue(undefined);
      isCanceling.value = false;
    });

    it('asks first, and names the pipeline', async () => {
      const wrapper = await mountItem('running');
      const cancel = wrapper.find('[data-testid="feed-item-cancel"]');

      expect(cancel.attributes('aria-label')).toBe('list_rows.cancel_pipeline');
      await cancel.trigger('click');

      expect(cancelPipeline).not.toHaveBeenCalled();
      expect(wrapper.find('[data-testid="cancel-dialog"]').attributes('data-number')).toBe('3');
    });

    it('cancels once confirmed and closes the question', async () => {
      const wrapper = await mountItem('running');
      await wrapper.find('[data-testid="feed-item-cancel"]').trigger('click');
      await wrapper.find('[data-testid="confirm"]').trigger('click');
      await flushPromises();

      expect(cancelPipeline).toHaveBeenCalledWith(7, 3);
      expect(wrapper.find('[data-testid="cancel-dialog"]').exists()).toBe(false);
    });

    it('shows the request as pending in the question', async () => {
      const wrapper = await mountItem('running');
      await wrapper.find('[data-testid="feed-item-cancel"]').trigger('click');
      isCanceling.value = true;
      await flushPromises();

      expect(wrapper.find('[data-testid="cancel-dialog"]').attributes('data-pending')).toBe('true');
    });

    it('drops the question when the run ends on its own', async () => {
      const wrapper = await mountItem('running');
      await wrapper.find('[data-testid="feed-item-cancel"]').trigger('click');
      const finished = { repo_id: 7, number: 3, status: 'success' } as unknown as PipelineFeed;
      await wrapper.setProps({ pipeline: finished });

      expect(wrapper.find('[data-testid="cancel-dialog"]').exists()).toBe(false);
    });
  });
});
