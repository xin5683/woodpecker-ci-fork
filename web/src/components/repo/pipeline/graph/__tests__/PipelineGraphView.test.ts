import type { Pipeline, PipelineStatus, PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { createI18n } from 'vue-i18n';
import PipelineGraphView from '../PipelineGraphView.vue';
import en from '~/assets/locales/en.json';

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

const getUserPendingApprovals = vi.fn();
const workflowApprove = vi.fn();
const loadPipeline = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getUserPendingApprovals, workflowApprove }),
}));

vi.mock('~/store/pipelines', () => ({
  usePipelineStore: () => ({ loadPipeline }),
}));

// 2026-01-01T00:00:00Z in unix seconds.
const START = 1767225600;

function step(pid: number, ppid: number, name: string, state: PipelineStatus, dependsOn: string[] = []): PipelineStep {
  return {
    id: pid,
    uuid: `step-${pid}`,
    pipeline_id: 1,
    pid,
    ppid,
    name,
    state,
    exit_code: 0,
    depends_on: dependsOn,
    original_step_id: 0,
    attempt: 1,
    started: state === 'pending' ? undefined : START,
    finished: state === 'running' || state === 'pending' ? undefined : START + 30,
  };
}

function workflow(pid: number, name: string, state: PipelineStatus, children: PipelineStep[]): PipelineWorkflow {
  return {
    id: pid,
    pipeline_id: 1,
    pid,
    name,
    pipeline_name: name,
    state,
    original_workflow_id: 0,
    attempt: 1,
    children,
  };
}

// "build" passed; "test" is running: clone -> unit (running), clone -> lint (passed), unit -> report (pending).
function pipelineFixture(testRunning = true, id = 1): Pipeline {
  const build = workflow(1, 'build', 'success', [step(11, 1, 'compile', 'success')]);
  const test = workflow(2, 'test', testRunning ? 'running' : 'success', [
    step(21, 2, 'clone', 'success'),
    step(22, 2, 'unit', testRunning ? 'running' : 'success', ['clone']),
    step(23, 2, 'lint', 'success', ['clone']),
    step(24, 2, 'report', testRunning ? 'pending' : 'success', ['unit']),
  ]);
  return {
    id,
    number: id,
    status: testRunning ? 'running' : 'success',
    workflows: [build, test],
  } as unknown as Pipeline;
}

function mountView(pipeline = pipelineFixture()) {
  return mount(PipelineGraphView, {
    props: { pipeline, selectedStepId: null },
    global: { plugins: [i18n] },
  });
}

function blockByName(wrapper: ReturnType<typeof mountView>, name: string) {
  const block = wrapper
    .findAll('[data-testid="graph-block"]')
    .find((b) => b.find('[data-testid="graph-block-header"]').text().includes(name));
  if (!block) throw new Error(`block ${name} not found`);
  return block;
}

function card(wrapper: ReturnType<typeof mountView>, name: string) {
  const found = wrapper
    .findAll('button[data-pid]')
    .find((b) => b.get('[data-testid="graph-card-name"]').text() === name);
  if (!found) throw new Error(`card ${name} not found`);
  return found;
}

function isExpanded(wrapper: ReturnType<typeof mountView>, name: string): boolean {
  return blockByName(wrapper, name).find('[data-testid="graph-block-header"]').attributes('aria-expanded') === 'true';
}

describe('pipelineGraphView', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date((START + 10) * 1000));
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('shows one summary chip per present state in order with its count', () => {
    const wrapper = mountView();
    const chips = wrapper.findAll('[data-testid="graph-summary-chip"]');
    expect(chips.map((c) => c.attributes('data-state'))).toEqual(['running', 'passed', 'pending']);
    expect(chips[0].text()).toContain('1');
    expect(chips[1].text()).toContain('3');
    expect(chips[2].text()).toContain('1');
  });

  it('dims every non-running card when the running chip is active and un-dims on a second click', async () => {
    const wrapper = mountView();
    const running = wrapper.find('[data-testid="graph-summary-chip"][data-state="running"]');
    await running.trigger('click');
    for (const name of ['clone', 'lint', 'report']) {
      expect(card(wrapper, name).classes()).toContain('opacity-20');
    }
    expect(card(wrapper, 'unit').classes()).not.toContain('opacity-20');
    expect(running.get('span').classes()).toContain('border-foreground');

    await running.trigger('click');
    expect(wrapper.findAll('button[data-state]').some((b) => b.classes().includes('opacity-20'))).toBe(false);
  });

  it('starts a passed workflow collapsed and a running one expanded', () => {
    const wrapper = mountView();
    expect(isExpanded(wrapper, 'build')).toBe(false);
    expect(isExpanded(wrapper, 'test')).toBe(true);
  });

  describe('unfolding what fits', () => {
    const STEP_HEIGHT = 100;
    const ownClientHeight = Object.getOwnPropertyDescriptors(HTMLElement.prototype).clientHeight;
    let viewHeight = 0;

    // An open block stands in for layout: its height grows with the steps it shows.
    beforeEach(() => {
      Object.defineProperties(HTMLElement.prototype, {
        clientHeight: { configurable: true, get: () => viewHeight },
        scrollHeight: {
          configurable: true,
          get(this: HTMLElement) {
            return this.querySelectorAll('button[data-pid]').length * STEP_HEIGHT;
          },
        },
      });
    });

    afterEach(() => {
      Object.defineProperty(HTMLElement.prototype, 'clientHeight', ownClientHeight);
      Reflect.deleteProperty(HTMLElement.prototype, 'scrollHeight');
    });

    it('opens every finished workflow when all of them fit', async () => {
      viewHeight = 1000;
      const wrapper = mountView(pipelineFixture(false));
      await flushPromises();
      expect(isExpanded(wrapper, 'build')).toBe(true);
      expect(isExpanded(wrapper, 'test')).toBe(true);
    });

    it('leaves a workflow folded when opening it would make the view scroll', async () => {
      viewHeight = 300;
      const wrapper = mountView(pipelineFixture(false));
      await flushPromises();
      expect(isExpanded(wrapper, 'build')).toBe(true);
      expect(isExpanded(wrapper, 'test')).toBe(false);
    });

    it('folds every finished workflow when none of them fit', async () => {
      viewHeight = 50;
      const wrapper = mountView(pipelineFixture(false));
      await flushPromises();
      expect(isExpanded(wrapper, 'build')).toBe(false);
      expect(isExpanded(wrapper, 'test')).toBe(false);
    });

    it('never moves a block once the view has settled', async () => {
      viewHeight = 300;
      const wrapper = mountView(pipelineFixture(false));
      await flushPromises();

      viewHeight = 1000;
      await wrapper.setProps({ pipeline: pipelineFixture(false) });
      await flushPromises();
      expect(isExpanded(wrapper, 'test')).toBe(false);
    });

    it('starts over for a different pipeline', async () => {
      viewHeight = 300;
      const wrapper = mountView(pipelineFixture(false));
      await flushPromises();

      viewHeight = 1000;
      await wrapper.setProps({ pipeline: pipelineFixture(false, 2) });
      await flushPromises();
      expect(isExpanded(wrapper, 'test')).toBe(true);
    });
  });

  it('keeps collapse state across pipeline prop updates', async () => {
    const wrapper = mountView();
    await wrapper.setProps({ pipeline: pipelineFixture(false) });
    expect(isExpanded(wrapper, 'test')).toBe(true);

    await blockByName(wrapper, 'test').find('[data-testid="graph-block-header"]').trigger('click');
    expect(isExpanded(wrapper, 'test')).toBe(false);
    await wrapper.setProps({ pipeline: pipelineFixture(true) });
    expect(isExpanded(wrapper, 'test')).toBe(false);
  });

  it('re-initialises collapse state when the pipeline id changes', async () => {
    const wrapper = mountView();
    await blockByName(wrapper, 'build').find('[data-testid="graph-block-header"]').trigger('click');
    expect(isExpanded(wrapper, 'build')).toBe(true);
    await wrapper.setProps({ pipeline: pipelineFixture(true, 2) });
    expect(isExpanded(wrapper, 'build')).toBe(false);
  });

  it('expands a collapsed block when the query matches a step inside it', async () => {
    const wrapper = mountView();
    expect(isExpanded(wrapper, 'build')).toBe(false);
    await wrapper.find('[data-testid="graph-search"]').setValue('compile');
    expect(isExpanded(wrapper, 'build')).toBe(true);
    expect(card(wrapper, 'compile').classes()).not.toContain('opacity-20');
    expect(card(wrapper, 'unit').classes()).toContain('opacity-20');
  });

  it('treats a whitespace-only query as no filter', async () => {
    const wrapper = mountView();
    await wrapper.find('[data-testid="graph-search"]').setValue('   ');
    expect(isExpanded(wrapper, 'build')).toBe(false);
    expect(wrapper.findAll('button[data-state]').some((b) => b.classes().includes('opacity-20'))).toBe(false);
  });

  it('highlights the hovered card neighbourhood and clears it on leave', async () => {
    const wrapper = mountView();
    const unit = card(wrapper, 'unit');
    await unit.trigger('mouseenter');
    expect(card(wrapper, 'lint').classes()).toContain('opacity-20');
    for (const name of ['clone', 'unit', 'report']) {
      expect(card(wrapper, name).classes()).not.toContain('opacity-20');
    }
    expect(wrapper.find('[data-edge="21-22"]').classes()).toContain('edge-highlight');
    expect(wrapper.find('[data-edge="22-24"]').classes()).toContain('edge-highlight');
    expect(wrapper.find('[data-edge="21-23"]').classes()).not.toContain('edge-highlight');

    await unit.trigger('mouseleave');
    expect(wrapper.findAll('button[data-state]').some((b) => b.classes().includes('opacity-20'))).toBe(false);
    expect(wrapper.findAll('.edge-highlight')).toHaveLength(0);
  });

  it('dims every edge while a chip is spotlit', async () => {
    const wrapper = mountView();
    expect(wrapper.findAll('.edge-dimmed')).toHaveLength(0);
    await wrapper.find('[data-testid="graph-summary-chip"][data-state="running"]').trigger('click');
    const edges = wrapper.findAll('path[data-edge]');
    expect(edges.length).toBeGreaterThan(0);
    for (const edge of edges) {
      expect(edge.classes()).toContain('edge-dimmed');
    }
  });

  it('dims every edge but the traced ones while a card is hovered', async () => {
    const wrapper = mountView();
    const unit = card(wrapper, 'unit');
    await unit.trigger('mouseenter');
    expect(wrapper.find('[data-edge="21-23"]').classes()).toContain('edge-dimmed');
    expect(wrapper.find('[data-edge="21-22"]').classes()).not.toContain('edge-dimmed');
    expect(wrapper.find('[data-edge="22-24"]').classes()).not.toContain('edge-dimmed');
    await unit.trigger('mouseleave');
    expect(wrapper.findAll('.edge-dimmed')).toHaveLength(0);
  });

  it('clears the spotlight when its state disappears from the pipeline', async () => {
    const wrapper = mountView();
    await wrapper.find('[data-testid="graph-summary-chip"][data-state="running"]').trigger('click');
    expect(card(wrapper, 'lint').classes()).toContain('opacity-20');

    await wrapper.setProps({ pipeline: pipelineFixture(false) });
    expect(wrapper.find('[data-testid="graph-summary-chip"][data-state="running"]').exists()).toBe(false);
    expect(wrapper.findAll('button[data-state]').some((b) => b.classes().includes('opacity-20'))).toBe(false);
    expect(wrapper.findAll('.edge-dimmed')).toHaveLength(0);
  });

  it('resets the filters, spotlight and hover when the pipeline id changes', async () => {
    const wrapper = mountView();
    await wrapper.find('[data-testid="graph-search"]').setValue('unit');
    wrapper.findComponent({ name: 'Select' }).vm.$emit('update:modelValue', 'test');
    await wrapper.find('[data-testid="graph-summary-chip"][data-state="running"]').trigger('click');
    await card(wrapper, 'lint').trigger('mouseenter');

    await wrapper.setProps({ pipeline: pipelineFixture(true, 2) });
    expect((wrapper.find('[data-testid="graph-search"]').element as HTMLInputElement).value).toBe('');
    expect(wrapper.findComponent({ name: 'Select' }).props('modelValue')).toBe('all');
    expect(wrapper.find('[aria-pressed="true"]').exists()).toBe(false);
    expect(wrapper.findAll('button[data-state]').some((b) => b.classes().includes('opacity-20'))).toBe(false);
    expect(wrapper.findAll('.edge-highlight')).toHaveLength(0);
  });

  it('clears the hover when a block is toggled under the pointer', async () => {
    const wrapper = mountView();
    // Collapsing "test" unmounts the hovered card without a mouseleave.
    await card(wrapper, 'unit').trigger('mouseenter');
    await blockByName(wrapper, 'test').find('[data-testid="graph-block-header"]').trigger('click');
    await blockByName(wrapper, 'build').find('[data-testid="graph-block-header"]').trigger('click');
    expect(card(wrapper, 'compile').classes()).not.toContain('opacity-20');
  });

  it('emits select-step with the pid of a clicked card', async () => {
    const wrapper = mountView();
    await card(wrapper, 'unit').trigger('click');
    expect(wrapper.emitted('selectStep')).toEqual([[22]]);
  });

  it('advances a running step elapsed time as now advances', async () => {
    const wrapper = mountView();
    expect(card(wrapper, 'unit').text()).toContain('10s');
    await vi.advanceTimersByTimeAsync(5000);
    await nextTick();
    expect(card(wrapper, 'unit').text()).toContain('15s');
  });

  it('opens the failed step from the jump button', async () => {
    const pipeline = pipelineFixture(false);
    pipeline.workflows![1].children[2] = step(23, 2, 'lint', 'failure', ['clone']);
    const wrapper = mountView(pipeline);

    await wrapper.get('[data-testid="graph-jump-failed"]').trigger('click');

    expect(wrapper.emitted('selectStep')).toEqual([[23]]);
  });

  it('emits pop-out and hides the button in a pop-out window', async () => {
    const wrapper = mountView();
    await wrapper.find('[data-testid="graph-pop-out"]').trigger('click');
    expect(wrapper.emitted('popOut')).toHaveLength(1);
    await wrapper.setProps({ popout: true });
    expect(wrapper.find('[data-testid="graph-pop-out"]').exists()).toBe(false);
  });

  it('expands the block of the selected step and scrolls its card into view', async () => {
    const scrollIntoView = vi.fn();
    Element.prototype.scrollIntoView = scrollIntoView;
    const wrapper = mount(PipelineGraphView, {
      props: { pipeline: pipelineFixture(), selectedStepId: 11 },
      global: { plugins: [i18n] },
    });
    await flushPromises();
    expect(isExpanded(wrapper, 'build')).toBe(true);
    expect(card(wrapper, 'compile').classes()).toContain('ring-2');
    expect(scrollIntoView).toHaveBeenCalledTimes(1);
    expect(scrollIntoView.mock.contexts[0]).toBe(card(wrapper, 'compile').element);
  });

  it('reveals a newly selected step', async () => {
    const scrollIntoView = vi.fn();
    Element.prototype.scrollIntoView = scrollIntoView;
    const wrapper = mountView();
    expect(isExpanded(wrapper, 'build')).toBe(false);
    await wrapper.setProps({ selectedStepId: 11 });
    await nextTick();
    expect(isExpanded(wrapper, 'build')).toBe(true);
    expect(scrollIntoView).toHaveBeenCalledTimes(1);
  });

  it('collapses and expands every block', async () => {
    const wrapper = mountView();
    await wrapper.find('[data-testid="graph-collapse-all"]').trigger('click');
    expect(isExpanded(wrapper, 'build')).toBe(false);
    expect(isExpanded(wrapper, 'test')).toBe(false);
    await wrapper.find('[data-testid="graph-expand-all"]').trigger('click');
    expect(isExpanded(wrapper, 'build')).toBe(true);
    expect(isExpanded(wrapper, 'test')).toBe(true);
  });

  it('lets an approver approve a gate from the graph and reloads the pipeline', async () => {
    getUserPendingApprovals.mockReset().mockResolvedValue({ approvals: [{ workflow: { id: 3 } }] });
    workflowApprove.mockReset().mockResolvedValue({});
    loadPipeline.mockReset().mockResolvedValue(undefined);
    const gated = workflow(3, 'deploy', 'blocked', [step(31, 3, 'rollout', 'pending')]);
    Object.assign(gated, { approval_state: 'pending', approval_users: ['pat-s'] });
    const pipeline = { id: 1, number: 9, status: 'blocked', workflows: [gated] } as unknown as Pipeline;
    const wrapper = mount(PipelineGraphView, {
      props: { pipeline, selectedStepId: null, repoId: 87 },
      global: { plugins: [i18n] },
    });
    await flushPromises();
    expect(getUserPendingApprovals).toHaveBeenCalledTimes(1);
    const approve = wrapper.get('[data-testid="graph-approve"]');
    expect(approve.attributes('disabled')).toBeUndefined();
    await approve.trigger('click');
    await flushPromises();
    expect(workflowApprove).toHaveBeenCalledWith(87, 9, 3);
    expect(loadPipeline).toHaveBeenCalledWith(87, 9);
  });

  it('does not ask for pending approvals without a repo', async () => {
    getUserPendingApprovals.mockReset();
    mountView();
    await flushPromises();
    expect(getUserPendingApprovals).not.toHaveBeenCalled();
  });
});

describe('pipelineGraphView on a phone', () => {
  beforeEach(() => {
    getUserPendingApprovals.mockReset();
    getUserPendingApprovals.mockResolvedValue({ approvals: [] });
    vi.stubGlobal(
      'matchMedia',
      vi.fn((query: string) => ({
        matches: query.includes('max-width'),
        media: query,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      })),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('keeps search and view controls behind one toggle', async () => {
    const wrapper = mountView();
    await flushPromises();
    const toggle = wrapper.find('[data-testid="graph-tools-toggle"]');

    expect(toggle.attributes('aria-expanded')).toBe('false');
    expect(wrapper.find('[data-testid="graph-search"]').exists()).toBe(false);

    await toggle.trigger('click');
    expect(toggle.attributes('aria-expanded')).toBe('true');
    expect(wrapper.find('[data-testid="graph-search"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="graph-layout-toggle"]').exists()).toBe(true);
    wrapper.unmount();
  });

  it('marks the toggle while a hidden filter is narrowing the graph', async () => {
    const wrapper = mountView();
    await flushPromises();
    const toggle = wrapper.find('[data-testid="graph-tools-toggle"]');
    await toggle.trigger('click');
    await wrapper.find('[data-testid="graph-search"]').setValue('unit');
    await toggle.trigger('click');

    expect(wrapper.find('[data-testid="graph-tools-active"]').exists()).toBe(true);
    wrapper.unmount();
  });
});
