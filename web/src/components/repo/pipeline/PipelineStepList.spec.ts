import { mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Pipeline, PipelineStep, PipelineWorkflow, Repo, RepoPermissions } from '~/lib/api/types';
import { StepType } from '~/lib/api/types';
import { ref } from 'vue';
import PipelineStepList from './PipelineStepList.vue';

const { getAgent, notify, loadPipeline } = vi.hoisted(() => ({
  getAgent: vi.fn(),
  notify: vi.fn(),
  loadPipeline: vi.fn(),
}));
vi.mock('~/compositions/useApiClient', () => ({ default: () => ({ getAgent }) }));
vi.mock('~/compositions/usePermissions', () => ({ default: () => ({ can: () => true }) }));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify }) }));
vi.mock('~/store/pipelines', () => ({ usePipelineStore: () => ({ loadPipeline }) }));

function step(overrides: Partial<PipelineStep> & Pick<PipelineStep, 'id' | 'pid' | 'ppid' | 'name'>): PipelineStep {
  return {
    uuid: `uuid-${overrides.id}`,
    pipeline_id: 1,
    state: 'success',
    exit_code: 0,
    original_step_id: 0,
    attempt: 1,
    ...overrides,
  };
}

// Mirrors issue #1520: a single "build-base" workflow that failed on its first
// attempt and succeeded after a rerun, so both attempts exist side by side.
function pipelineWithTwoAttempts(): Pipeline {
  const attempt1: PipelineWorkflow = {
    id: 10,
    pipeline_id: 1,
    pid: 1,
    name: 'build-base',
    pipeline_name: 'build-base',
    state: 'failure',
    original_workflow_id: 0,
    attempt: 1,
    children: [
      step({ id: 100, pid: 2, ppid: 1, name: 'clone', type: StepType.Clone }),
      step({ id: 101, pid: 3, ppid: 1, name: 'build-ubuntu', state: 'failure', exit_code: 1 }),
    ],
  };
  const attempt2: PipelineWorkflow = {
    id: 11,
    pipeline_id: 1,
    pid: 4,
    name: 'build-base',
    pipeline_name: 'build-base',
    state: 'success',
    original_workflow_id: 10,
    attempt: 2,
    children: [
      step({ id: 102, pid: 5, ppid: 4, name: 'clone', type: StepType.Clone, original_step_id: 100, attempt: 2 }),
      step({ id: 103, pid: 6, ppid: 4, name: 'build-ubuntu', original_step_id: 101, attempt: 2 }),
    ],
  };

  return {
    id: 1,
    number: 1,
    parent: 0,
    event: 'push',
    status: 'success',
    created: 0,
    updated: 0,
    started: 0,
    finished: 0,
    deploy_to: '',
    commit: 'abcdef0123456789',
    branch: 'main',
    message: 'commit',
    timestamp: 0,
    ref: 'refs/heads/main',
    refspec: '',
    clone_url: '',
    title: '',
    sender: 'someone',
    author: 'someone',
    author_avatar: '',
    author_email: '',
    forge_url: '',
    reviewed_by: '',
    reviewed: 0,
    logs_deleted: 0,
    workflows: [attempt1, attempt2],
  } as Pipeline;
}

function mountList(selectedStepId: number, pipeline = pipelineWithTwoAttempts()) {
  return mount(PipelineStepList, {
    props: { pipeline, selectedStepId },
    global: {
      provide: {
        repo: ref({ id: 1, forge_id: 1 } as Repo),
        'repo-permissions': ref({ pull: true, push: true, admin: false } as RepoPermissions),
      },
      stubs: {
        Icon: { template: '<span />' },
        UserAvatar: { template: '<span />' },
        PipelineStatusIcon: { template: '<span />' },
        PipelineStepDuration: { template: '<span />' },
        ScrollArea: { template: '<div><slot /></div>' },
        TooltipProvider: { template: '<div><slot /></div>' },
        Tooltip: { template: '<div><slot /></div>' },
        TooltipTrigger: { template: '<div><slot /></div>' },
        TooltipContent: { template: '<div />' },
        DropdownMenu: { template: '<div><slot /></div>' },
        DropdownMenuTrigger: { template: '<div data-test="attempt-trigger"><slot /></div>' },
        DropdownMenuContent: { template: '<div><slot /></div>' },
        DropdownMenuItem: { template: '<div data-test="attempt-item"><slot /></div>' },
      },
    },
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  getAgent.mockResolvedValue({ id: 1, name: 'agent-1' });
});

// One switcher per workflow: steps follow the workflow's run, so they carry none of their own.
const attemptShown = (wrapper: ReturnType<typeof mountList>) =>
  wrapper.findAll('[data-test="attempt-trigger"] button').map((button) => button.attributes('data-attempt'));

describe('workflow attempt switching (issue #1520)', () => {
  it('shows the picked attempt after selecting a previous run', async () => {
    // The latest attempt (#2) is shown initially, with its build-ubuntu step selected.
    const wrapper = mountList(6);
    expect(attemptShown(wrapper)).toEqual(['2']);

    // Open the workflow attempt dropdown and pick the first (failed) run.
    const items = wrapper.findAll('[data-test="attempt-item"]');
    const firstRun = items.find((item) => item.attributes('data-attempt') === '1');
    expect(firstRun).toBeDefined();
    await firstRun!.trigger('click');

    // The parent routes the emitted step id into the URL and passes it back down.
    const emitted = wrapper.emitted('update:selected-step-id');
    expect(emitted).toBeTruthy();
    const newStepId = emitted!.at(-1)![0] as number;
    expect(newStepId).toBe(3); // build-ubuntu of attempt #1: same step, previous run
    await wrapper.setProps({ selectedStepId: newStepId });

    // The step list must now show attempt #1 and highlight the selected step.
    expect(attemptShown(wrapper)).toEqual(['1']);
    expect(wrapper.findAll('.bg-accent').length).toBeGreaterThan(0);
  });

  it('keeps showing the latest attempt while a step of it is selected', async () => {
    const wrapper = mountList(5); // clone of attempt #2
    expect(attemptShown(wrapper)).toEqual(['2']);
    expect(wrapper.findAll('.bg-accent').length).toBeGreaterThan(0);
  });

  it('deep-links into a previous run when the route points at one of its steps', async () => {
    const wrapper = mountList(2); // clone of attempt #1
    expect(attemptShown(wrapper)).toEqual(['1']);
    expect(wrapper.findAll('.bg-accent').length).toBeGreaterThan(0);
  });
});

describe('workflow cancel control', () => {
  function runningPipeline() {
    const pipeline = pipelineWithTwoAttempts();
    pipeline.workflows = [{ ...pipeline.workflows![1], state: 'running' }];
    return pipeline;
  }

  it('stays out of the red a failure uses', () => {
    const wrapper = mountList(6, runningPipeline());
    const control = wrapper.get('[data-testid="workflow-cancel"]');

    expect(control.attributes('aria-label')).toBe('repo.pipeline.actions.cancel_workflow');
    expect(control.classes().join(' ')).not.toMatch(/red|destructive/);
  });

  it('leaves a finished workflow without one', () => {
    expect(mountList(6).find('[data-testid="workflow-cancel"]').exists()).toBe(false);
  });
});

describe('cache steps', () => {
  it('marks only the steps added for the cache section', () => {
    const pipeline = pipelineWithTwoAttempts();
    pipeline.workflows![1].children.push(
      step({ id: 104, pid: 7, ppid: 4, name: 'restore-cache', type: StepType.Cache }),
    );
    expect(mountList(6, pipeline).findAll('[data-testid="cache-step-marker"]')).toHaveLength(1);
    expect(mountList(6).findAll('[data-testid="cache-step-marker"]')).toHaveLength(0);
  });
});

describe('collapsing a workflow', () => {
  function twoWorkflows(): Pipeline {
    const pipeline = pipelineWithTwoAttempts();
    const [first] = pipeline.workflows!;
    const other: PipelineWorkflow = {
      ...first,
      id: 20,
      pid: 7,
      name: 'lint',
      pipeline_name: 'lint',
      state: 'success',
      children: [step({ id: 200, pid: 8, ppid: 7, name: 'golangci', state: 'skipped' })],
    };
    pipeline.workflows = [{ ...first, state: 'success', original_workflow_id: 0 }, other];
    return pipeline;
  }

  function stepsOf(wrapper: ReturnType<typeof mountList>, index: number) {
    return wrapper.findAll<HTMLElement>('[data-testid="workflow-steps"]')[index];
  }

  it('takes the contents of a collapsed workflow out of the page, rerun included', async () => {
    const wrapper = mountList(undefined as unknown as number, twoWorkflows());

    expect(stepsOf(wrapper, 1).element.style.display).toBe('none');
    expect(stepsOf(wrapper, 1).find('[aria-label="repo.pipeline.actions.rerun_step"]').exists()).toBe(true);

    await wrapper.findAll('[data-testid="workflow-toggle"]')[1].trigger('click');
    expect(stepsOf(wrapper, 1).element.style.display).not.toBe('none');
  });

  it('keeps the disclosure beside the row actions rather than around them', () => {
    const wrapper = mountList(6);

    expect(wrapper.find('[role="button"]').exists()).toBe(false);
    const toggle = wrapper.get('[data-testid="workflow-toggle"]');
    expect(toggle.attributes('aria-expanded')).toBe('true');
    expect(toggle.findAll('button, a')).toHaveLength(0);
    for (const button of wrapper.findAll('[data-testid="step-select"]')) {
      expect(button.findAll('button, a')).toHaveLength(0);
    }
  });

  it('marks only the selected step as current', () => {
    const wrapper = mountList(6);

    expect(wrapper.findAll('[aria-current="step"]')).toHaveLength(1);
  });
});

describe('workflow error', () => {
  const error = 'CI quota denied (linux): the CI time quota "CI quota (all)" is used up';

  function stoppedPipeline(state: PipelineWorkflow['state'], workflowError?: string): Pipeline {
    const pipeline = pipelineWithTwoAttempts();
    const [first] = pipeline.workflows!;
    pipeline.workflows = [
      {
        ...first,
        state,
        error: workflowError,
        children: first.children.map((child) => ({ ...child, state: 'skipped' as const })),
      },
    ];
    return pipeline;
  }

  it('shows the error a workflow stopped with', () => {
    const shown = mountList(2, stoppedPipeline('failure', error)).get('[data-testid="workflow-error"]');

    expect(shown.text()).toBe(error);
  });

  it('shows nothing for a workflow without an error', () => {
    expect(mountList(2, stoppedPipeline('failure')).find('[data-testid="workflow-error"]').exists()).toBe(false);
    expect(mountList(2, stoppedPipeline('success', error)).find('[data-testid="workflow-error"]').exists()).toBe(false);
  });
});
