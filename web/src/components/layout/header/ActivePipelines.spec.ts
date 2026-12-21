import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';

import ActivePipelines from './ActivePipelines.vue';

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('~/compositions/usePipelineFeed', () => ({
  default: () => ({
    activePipelines: ref([{ status: 'running' }, { status: 'pending' }, { status: 'blocked' }]),
    pendingWorkflowApprovals: ref([]),
    toggle: vi.fn(),
    load: vi.fn(),
  }),
}));

const store = { sseLost: false };
vi.mock('~/store/pipelines', () => ({ usePipelineStore: () => store }));

const passthrough = defineComponent({
  setup:
    (_, { slots }) =>
    () =>
      h('div', slots.default?.()),
});

function mountTrigger(sseLost: boolean) {
  store.sseLost = sseLost;
  return mount(ActivePipelines, {
    global: {
      mocks: { $t: (key: string) => key },
      stubs: {
        Icon: true,
        Spinner: true,
        TooltipProvider: passthrough,
        Tooltip: passthrough,
        TooltipTrigger: passthrough,
        TooltipContent: passthrough,
      },
    },
  });
}

describe('activePipelines', () => {
  it('explains each bare count in words', () => {
    const wrapper = mountTrigger(false);

    const label = wrapper.get('[data-testid="pipeline-feed-trigger"]').attributes('aria-label');
    expect(label).toContain('repo.pipeline.status.running: 1');
    expect(label).toContain('repo.pipeline.status.pending: 1');
    expect(label).toContain('navbar.approvals.pipelines: 1');
    expect(wrapper.text()).toContain('repo.pipeline.status.running: 1');
  });

  it('spells out the most urgent count instead of bare numbers', () => {
    const wrapper = mountTrigger(false);

    expect(wrapper.get('[data-testid="pipeline-feed-trigger"]').text()).toContain('nav_queue_running');
  });

  it('shows the lost stream from the app header, whatever page is open', () => {
    expect(mountTrigger(false).find('[data-testid="live-updates-paused"]').exists()).toBe(false);
    expect(mountTrigger(true).find('[data-testid="live-updates-paused"]').exists()).toBe(true);
  });
});
