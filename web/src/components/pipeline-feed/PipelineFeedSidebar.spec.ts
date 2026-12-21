import { mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';

import type { PipelineFeed } from '~/lib/api/types';

import { resetPipelineFeedDismissals } from '~/compositions/usePipelineFeedDismissals';

import PipelineFeedSidebar from './PipelineFeedSidebar.vue';

const pipelines = ref<PipelineFeed[]>([]);
const approvals = ref<unknown[]>([]);

vi.mock('vue-router', () => ({ useRoute: () => ({ fullPath: '/' }) }));
vi.mock('~/components/ui/sidebar/utils', async (importOriginal) => ({
  ...(await importOriginal<typeof import('~/components/ui/sidebar/utils')>()),
  useSidebar: () => ({ state: { value: 'expanded' } }),
}));
vi.mock('~/compositions/usePipelineFeed', () => ({
  default: () => ({
    close: vi.fn(),
    isOpen: ref(true),
    sortedPipelines: pipelines,
    pendingWorkflowApprovals: approvals,
  }),
}));

const passthrough = defineComponent({
  setup:
    (_, { slots }) =>
    () =>
      h('div', slots.default?.()),
});

const RowStub = defineComponent({
  props: { pipeline: { type: Object, required: true }, dismissible: Boolean },
  emits: ['dismiss'],
  template:
    '<i data-testid="row">{{ pipeline.id }}</i><b v-if="dismissible" data-testid="dismiss" @click="$emit(\'dismiss\')" />',
});

const HOUR = 60 * 60;

function feedPipeline(
  id: number,
  status: string,
  ageSeconds = HOUR,
  extra: Record<string, unknown> = {},
): PipelineFeed {
  const finished = Math.floor(Date.now() / 1000) - ageSeconds;
  return {
    id,
    number: id,
    repo_id: 1,
    status,
    created: finished,
    finished,
    event: 'push',
    ref: `refs/heads/branch-${id}`,
    message: '',
    deploy_to: '',
    ...extra,
  } as unknown as PipelineFeed;
}

function mountSidebar(list: PipelineFeed[], gates: unknown[] = []) {
  pipelines.value = list;
  approvals.value = gates;
  return mount(PipelineFeedSidebar, {
    global: {
      mocks: { $t: (key: string) => key },
      stubs: {
        Sheet: passthrough,
        SheetContent: passthrough,
        SheetHeader: passthrough,
        SheetTitle: passthrough,
        SheetDescription: passthrough,
        Icon: true,
        PipelineFeedItem: RowStub,
        RouterLink: { template: '<a><slot /></a>' },
      },
    },
  });
}

function rowsAfter(wrapper: ReturnType<typeof mountSidebar>, section: string): string[] {
  const nodes = wrapper.findAll('h3, [data-testid="row"]').map((node) => node.text());
  const start = nodes.findIndex((text) => text.startsWith(section));
  if (start === -1) return [];
  const rest = nodes.slice(start + 1);
  const end = rest.findIndex((text) => text.startsWith('pipeline_feed_sections.'));
  return end === -1 ? rest : rest.slice(0, end);
}

beforeEach(() => {
  resetPipelineFeedDismissals();
});

describe('pipelineFeedSidebar grouping', () => {
  it('leads with what needs attention, failures first', () => {
    const wrapper = mountSidebar([
      feedPipeline(1, 'pending'),
      feedPipeline(2, 'running'),
      feedPipeline(3, 'blocked'),
      feedPipeline(4, 'success'),
      feedPipeline(5, 'failure'),
    ]);

    expect(wrapper.findAll('h3').map((node) => node.text().split(' ')[0])).toEqual([
      'pipeline_feed_sections.attention',
      'pipeline_feed_sections.active',
      'pipeline_feed_sections.recent',
    ]);
    expect(rowsAfter(wrapper, 'pipeline_feed_sections.attention')).toEqual(['5', '3']);
    expect(rowsAfter(wrapper, 'pipeline_feed_sections.active')).toEqual(['1', '2']);
    expect(rowsAfter(wrapper, 'pipeline_feed_sections.recent')).toEqual(['4']);
  });

  it('files old failures under recent so they cannot bury running work', () => {
    const wrapper = mountSidebar([feedPipeline(1, 'failure', 25 * HOUR), feedPipeline(2, 'running')]);

    expect(rowsAfter(wrapper, 'pipeline_feed_sections.attention')).toEqual([]);
    expect(rowsAfter(wrapper, 'pipeline_feed_sections.recent')).toEqual(['1']);
  });

  it('keeps a pipeline waiting for approval in attention however old it is', () => {
    const wrapper = mountSidebar([feedPipeline(1, 'blocked', 72 * HOUR)]);

    expect(rowsAfter(wrapper, 'pipeline_feed_sections.attention')).toEqual(['1']);
  });

  it('counts workflow gates as needing attention', () => {
    const wrapper = mountSidebar(
      [],
      [{ workflow: { id: 9, name: 'release' }, repo_id: 1, pipeline_number: 2, repo_full_name: 'a/b' }],
    );

    expect(wrapper.find('[data-testid="feed-section-attention"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="feed-approval"]').text()).toContain('release');
  });
});

describe('pipelineFeedSidebar clearing attention', () => {
  it('drops a failure once a newer run of the same ref exists', () => {
    const wrapper = mountSidebar([
      feedPipeline(1, 'failure', HOUR, { ref: 'refs/pull/359/head', event: 'pull_request' }),
      feedPipeline(2, 'running', 0, { ref: 'refs/pull/359/head', event: 'pull_request' }),
      feedPipeline(3, 'failure', HOUR, { ref: 'refs/pull/19/head', event: 'pull_request' }),
    ]);

    expect(rowsAfter(wrapper, 'pipeline_feed_sections.attention')).toEqual(['3']);
    expect(rowsAfter(wrapper, 'pipeline_feed_sections.recent')).toEqual(['1']);
  });

  it('keeps cron jobs on the same branch apart', () => {
    const wrapper = mountSidebar([
      feedPipeline(1, 'failure', HOUR, { event: 'cron', ref: 'refs/heads/main', message: 'pages' }),
      feedPipeline(2, 'failure', HOUR, { event: 'cron', ref: 'refs/heads/main', message: 'daily' }),
      feedPipeline(3, 'failure', HOUR, { event: 'cron', ref: 'refs/heads/main', message: 'pages' }),
    ]);

    expect(rowsAfter(wrapper, 'pipeline_feed_sections.attention')).toEqual(['2', '3']);
  });

  it('dismisses a single failure', async () => {
    const wrapper = mountSidebar([feedPipeline(1, 'failure'), feedPipeline(2, 'failure'), feedPipeline(3, 'blocked')]);

    await wrapper.findAll('[data-testid="dismiss"]')[0].trigger('click');

    expect(rowsAfter(wrapper, 'pipeline_feed_sections.attention')).toEqual(['2', '3']);
    expect(rowsAfter(wrapper, 'pipeline_feed_sections.recent')).toEqual(['1']);
  });

  it('clears all failures but leaves blocked pipelines', async () => {
    const wrapper = mountSidebar([feedPipeline(1, 'failure'), feedPipeline(2, 'failure'), feedPipeline(3, 'blocked')]);

    await wrapper.find('[data-testid="feed-attention-clear"]').trigger('click');

    expect(rowsAfter(wrapper, 'pipeline_feed_sections.attention')).toEqual(['3']);
    expect(wrapper.find('[data-testid="feed-attention-clear"]').exists()).toBe(false);
  });
});
