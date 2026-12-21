import { mount } from '@vue/test-utils';
import { computed, ref } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Pipeline as PipelineData, PipelineWorkflow } from '~/lib/api/types';
import Pipeline from './Pipeline.vue';

vi.mock('~/compositions/useApiClient', () => ({ default: () => ({}) }));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify: vi.fn() }) }));
vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: vi.fn() }));
vi.mock('~/store/pipelines', () => ({ usePipelineStore: () => ({}) }));
const contentWidth = ref(0);
vi.mock('@vueuse/core', async (original) => ({
  ...(await original<typeof import('@vueuse/core')>()),
  useElementSize: () => ({ width: contentWidth, height: ref(0) }),
}));
const selectStep = vi.fn();
vi.mock('~/compositions/usePipelineNavigation', () => ({
  usePipelineNavigation: ({ stepIdProp }: { stepIdProp: { value: string } }) => ({
    selectedStepId: computed({
      get: () => Number(stepIdProp.value),
      set: (value) => selectStep(value),
    }),
    previousStepId: ref(null),
    nextStepId: ref(null),
    autoFollowEnabled: ref(false),
    handleAutoFollowUpdate: vi.fn(),
  }),
}));

function workflow(id: number, state: PipelineWorkflow['state'], gated = false): PipelineWorkflow {
  return {
    id,
    pid: id,
    pipeline_id: 1,
    name: `workflow-${id}`,
    pipeline_name: `workflow-${id}`,
    state,
    original_workflow_id: 0,
    attempt: 1,
    approval_state: gated ? (state === 'declined' ? 'declined' : 'pending') : '',
    children: [{ id: id * 10, pid: id * 10, name: 'step', state: state === 'declined' ? 'skipped' : state }],
  } as PipelineWorkflow;
}

const withStepIdentitySlot = { template: '<div data-step-identity><slot name="step-identity" /></div>' };

function mountPipeline(
  status: PipelineData['status'],
  workflows: PipelineWorkflow[] | undefined,
  stepId: string | null = '10',
  load: Partial<Record<'loaded' | 'loading' | 'error', ReturnType<typeof ref>>> = {},
  stubs: { PipelineLog?: typeof withStepIdentitySlot } = {},
) {
  const loadState = { loaded: ref(true), loading: ref(false), error: ref(), reload: vi.fn(), ...load };
  return mount(Pipeline, {
    shallow: true,
    props: { stepId },
    global: {
      renderStubDefaultSlot: true,
      stubs,
      provide: {
        pipeline: ref({ id: 1, number: 1, status, workflows }),
        repo: ref({ id: 1, full_name: 'owner/repo' }),
        'repo-permissions': ref({ push: true }),
        'pipeline-load': loadState,
      },
    },
  });
}

describe('step pane width', () => {
  afterEach(() => {
    contentWidth.value = 0;
  });

  it('keeps the step pane where the content is wide enough for it', () => {
    contentWidth.value = 720;
    const wrapper = mountPipeline('success', [workflow(1, 'success')]);
    expect(wrapper.findComponent({ name: 'PipelineStepList' }).exists()).toBe(true);
    expect(wrapper.findComponent({ name: 'PipelineStepSelector' }).exists()).toBe(false);
    wrapper.unmount();
  });

  it('swaps the pane for a compact selector in the log header below that width', () => {
    contentWidth.value = 719;
    const wrapper = mountPipeline('success', [workflow(1, 'success')], '10', {}, { PipelineLog: withStepIdentitySlot });
    expect(wrapper.findComponent({ name: 'PipelineStepList' }).exists()).toBe(false);
    expect(wrapper.find('[data-step-identity]').findComponent({ name: 'PipelineStepSelector' }).exists()).toBe(true);
    wrapper.unmount();
  });

  it('offers no show-steps button in the compact layout, where it could not bring them back', () => {
    localStorage.setItem('crow:pipeline-sidebar-collapsed', 'true');
    contentWidth.value = 719;
    const wrapper = mountPipeline('success', [workflow(1, 'success')], '10', {}, { PipelineLog: withStepIdentitySlot });
    expect(wrapper.find('[aria-label="repo.pipeline.show_steps"]').exists()).toBe(false);
    wrapper.unmount();
    localStorage.removeItem('crow:pipeline-sidebar-collapsed');
  });

  it('keeps the selector available when no log is showing', () => {
    contentWidth.value = 719;
    const wrapper = mountPipeline('blocked', [workflow(1, 'blocked')], '10', {}, { PipelineLog: withStepIdentitySlot });
    expect(wrapper.find('[data-step-identity]').exists()).toBe(false);
    expect(wrapper.findComponent({ name: 'PipelineStepSelector' }).exists()).toBe(true);
    wrapper.unmount();
  });
});

describe('workflow approval display', () => {
  it.each(['blocked', 'declined'] as const)('keeps completed logs mounted when a sibling is %s', async (status) => {
    const wrapper = mountPipeline(status, [workflow(1, 'success'), workflow(2, status, true)]);
    expect(wrapper.findComponent({ name: 'PipelineLog' }).exists()).toBe(true);
    expect(wrapper.findComponent({ name: 'PipelineLogMobile' }).exists()).toBe(true);
    expect(wrapper.text()).not.toContain('repo.pipeline.protected.awaits');
    expect(wrapper.text()).not.toContain('repo.pipeline.protected.declined');

    await wrapper.setProps({ stepId: '20' });
    expect(wrapper.findComponent({ name: 'WorkflowApprovalPanel' }).exists()).toBe(true);
    // Mobile step navigation stays mounted even on a declined workflow.
    expect(wrapper.findComponent({ name: 'PipelineLogMobile' }).exists()).toBe(true);
    wrapper.unmount();
  });

  it('retains approval controls for a pipeline-level block', () => {
    const wrapper = mountPipeline('blocked', [workflow(1, 'blocked')]);
    expect(wrapper.findComponent({ name: 'PipelineApprovalPanel' }).exists()).toBe(true);
    expect(wrapper.findComponent({ name: 'PipelineLog' }).exists()).toBe(false);
    wrapper.unmount();
  });

  describe('before the full record arrived', () => {
    it('shows a skeleton rather than an empty step list while loading', () => {
      const wrapper = mountPipeline('failure', undefined, null, { loaded: ref(false), loading: ref(true) });
      expect(wrapper.findComponent({ name: 'PageState' }).props()).toMatchObject({ loading: true, empty: true });
      expect(wrapper.findComponent({ name: 'PipelineStepList' }).exists()).toBe(false);
      wrapper.unmount();
    });

    it('hands a failed request to the shared error state', () => {
      const failure = new Error('boom');
      const wrapper = mountPipeline('failure', undefined, null, { loaded: ref(false), error: ref(failure) });
      expect(wrapper.findComponent({ name: 'PageState' }).props('error')).toBe(failure);
      expect(wrapper.findComponent({ name: 'PipelineStepList' }).exists()).toBe(false);
      wrapper.unmount();
    });

    it('trusts an empty pipeline once the record is complete', () => {
      const wrapper = mountPipeline('success', undefined, null);
      expect(wrapper.findComponent({ name: 'PageState' }).exists()).toBe(false);
      expect(wrapper.findComponent({ name: 'PipelineStepList' }).exists()).toBe(true);
      wrapper.unmount();
    });
  });

  describe('landing step', () => {
    beforeEach(() => {
      selectStep.mockClear();
    });

    it('opens a failed pipeline on its failed step', () => {
      mountPipeline('failure', [workflow(1, 'success'), workflow(2, 'failure')], null);
      expect(selectStep).toHaveBeenCalledExactlyOnceWith(20);
    });

    it('holds the log back until the route reaches the failed step', async () => {
      const wrapper = mountPipeline('failure', [workflow(1, 'failure')], null);
      expect(wrapper.findComponent({ name: 'PipelineLog' }).exists()).toBe(false);

      await wrapper.setProps({ stepId: '10' });
      expect(wrapper.findComponent({ name: 'PipelineLog' }).exists()).toBe(true);
    });

    it('keeps an explicit step in the URL', () => {
      mountPipeline('failure', [workflow(1, 'success'), workflow(2, 'failure')], '10');
      expect(selectStep).not.toHaveBeenCalled();
    });

    it('prefers the failed step over a gated workflow', () => {
      mountPipeline('failure', [workflow(1, 'pending', true), workflow(2, 'failure')], null);
      expect(selectStep).toHaveBeenCalledExactlyOnceWith(20);
    });

    it('opens a running pipeline on its running step rather than a finished one', () => {
      const running = workflow(2, 'running');
      running.children = [
        { id: 20, pid: 20, name: 'clone', state: 'success' },
        { id: 21, pid: 21, name: 'compile', state: 'running' },
      ] as PipelineWorkflow['children'];
      mountPipeline('running', [workflow(1, 'success'), running], null);
      expect(selectStep).toHaveBeenCalledExactlyOnceWith(21);
    });

    it('leaves a pipeline that did not fail on its default step', () => {
      mountPipeline('success', [workflow(1, 'success')], null);
      expect(selectStep).not.toHaveBeenCalled();
    });
  });
});
