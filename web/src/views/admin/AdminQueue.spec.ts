import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import AdminQueue from './AdminQueue.vue';

const getQueueInfo = vi.fn();
const pauseQueue = vi.fn();
const resumeQueue = vi.fn();
const cancelQueueTask = vi.fn();
const cancelQueueTasks = vi.fn();
const notify = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getQueueInfo, pauseQueue, resumeQueue, cancelQueueTask, cancelQueueTasks }),
}));

vi.mock('~/compositions/usePermissions', () => ({
  default: () => ({ can: () => true }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify }),
}));

vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: () => {} }));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

const queueInfo = {
  paused: false,
  pending: [],
  running: [],
  waiting_on_deps: [],
  agents: [],
  stuck_threshold: 0,
  stats: { worker_count: 1, pending_count: 0, waiting_on_deps_count: 0, running_count: 0 },
};

function task(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    pid: 1,
    name: `task-${id}`,
    labels: { 'crowci/repo-full-name': 'acme/app', platform: 'linux/amd64' },
    dependencies: [],
    dep_status: {},
    run_on: [],
    agent_id: 0,
    agent_name: '',
    pipeline_id: 1,
    pipeline_number: 7,
    repo_id: 1,
    pipeline_created: 100,
    pipeline_started: 0,
    ...overrides,
  };
}

function setVisibility(state: DocumentVisibilityState) {
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue(state);
  document.dispatchEvent(new Event('visibilitychange'));
}

const cleanups: (() => void)[] = [];

function buttonNamed(label: string) {
  return [...document.body.querySelectorAll('button')].filter((b) => b.textContent?.trim() === label);
}

function buttonStartingWith(label: string) {
  return [...document.body.querySelectorAll('button')].filter((b) => b.textContent?.trim().startsWith(label));
}

describe('adminQueue pause', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    getQueueInfo.mockResolvedValue(queueInfo);
    pauseQueue.mockResolvedValue(undefined);
  });

  // A test that fails before its own unmount must not leave a poll running for the next one.
  afterEach(() => {
    cleanups.splice(0).forEach((cleanup) => cleanup());
    document.body.innerHTML = '';
  });

  async function mountQueue(extraStubs: Record<string, object> = {}) {
    const wrapper = mount(AdminQueue, {
      attachTo: document.body,
      global: {
        mocks: { $t: (key: string) => key },
        stubs: {
          Settings: { template: '<div><slot name="titleBadge" /><slot name="headerActions" /><slot /></div>' },
          QueueBacklogChart: true,
          ...extraStubs,
        },
      },
    });
    cleanups.push(() => {
      if (wrapper.vm.$.isUnmounted === false) wrapper.unmount();
    });
    await flushPromises();
    return wrapper;
  }

  it('asks before pausing the whole instance', async () => {
    const wrapper = await mountQueue();

    buttonNamed('admin.settings.queue.pause')[0].click();
    await flushPromises();

    expect(pauseQueue).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain('admin.settings.queue.pause_confirm_title');
    wrapper.unmount();
  });

  it('pauses once the dialog is confirmed', async () => {
    const wrapper = await mountQueue();

    buttonNamed('admin.settings.queue.pause')[0].click();
    await flushPromises();
    buttonNamed('admin.settings.queue.pause').at(-1)!.click();
    await flushPromises();

    expect(pauseQueue).toHaveBeenCalledOnce();
    expect(document.body.textContent).not.toContain('admin.settings.queue.pause_confirm_title');
    wrapper.unmount();
  });

  it('opens on the causes when tasks are stuck', async () => {
    getQueueInfo.mockResolvedValue({
      ...queueInfo,
      running: [task('1', { agent_id: 3, agent_name: 'linux-01' })],
      pending: [
        task('2', {
          stuck_reason: 'waited_too_long',
          placement: { reason: 'no_agent', missing_labels: { gpu: 'nvidia' }, agent_count: 0 },
        }),
      ],
    });
    const wrapper = await mountQueue();

    expect(wrapper.find('[data-testid="queue-health"]').text()).toBe('admin.settings.queue.health.attention');
    expect(wrapper.findAll('[data-testid="queue-cause"]')).toHaveLength(1);
    expect(wrapper.findAll('[data-testid="queue-task-row"]')).toHaveLength(0);
    wrapper.unmount();
  });

  it('opens a cause to list its tasks', async () => {
    getQueueInfo.mockResolvedValue({
      ...queueInfo,
      pending: [
        task('1', { placement: { reason: 'agents_offline', agent_count: 1, agents: ['mac'] } }),
        task('2', { placement: { reason: 'no_agent', missing_labels: { gpu: 'nvidia' }, agent_count: 0 } }),
        task('3'),
      ],
    });
    const wrapper = await mountQueue();
    expect(wrapper.findAll('[data-testid="queue-task-row"]')).toHaveLength(0);
    expect(wrapper.findAll('[data-testid="queue-cause"]')).toHaveLength(2);

    await wrapper.findAll('[data-testid="queue-cause"]')[1].trigger('click');
    await flushPromises();

    expect(wrapper.findAll('[data-testid="queue-task-row"]')).toHaveLength(1);
    expect(wrapper.findAll('[data-testid="queue-cause"]')).toHaveLength(0);
    wrapper.unmount();
  });

  it('cancels a pending task through the batch endpoint', async () => {
    getQueueInfo.mockResolvedValue({ ...queueInfo, pending: [task('2')] });
    cancelQueueTasks.mockResolvedValue({ canceled: 1, failed: null });
    const wrapper = await mountQueue();

    (wrapper.get('[data-testid="row-actions"] button').element as HTMLButtonElement).click();
    await flushPromises();
    buttonNamed('admin.settings.queue.cancel_task').at(-1)!.click();
    await flushPromises();

    expect(cancelQueueTasks).toHaveBeenCalledWith(['2']);
    expect(cancelQueueTask).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it('cancels every selected task, not only the rendered page', async () => {
    const pending = Array.from({ length: 101 }, (_, index) => task(String(index + 1)));
    getQueueInfo.mockResolvedValue({ ...queueInfo, pending });
    cancelQueueTasks.mockImplementation(async (ids: string[]) => ({ canceled: ids.length, failed: null }));
    // Keyed by the local name in the view; rendering a page of real rows is slow on a busy runner.
    const wrapper = await mountQueue({ TaskTable: { name: 'QueueTaskTable', props: ['tasks'], template: '<div />' } });
    const table = wrapper.getComponent({ name: 'QueueTaskTable' });

    expect(table.props('tasks')).toHaveLength(100);
    expect(wrapper.findAll('[data-testid="queue-task-row"]')).toHaveLength(0);

    await table.vm.$emit('selectAll', true);
    await flushPromises();
    buttonStartingWith('admin.settings.queue.cancel_selected')[0].click();
    await flushPromises();
    buttonNamed('admin.settings.queue.cancel_selected').at(-1)!.click();
    await flushPromises();

    expect(cancelQueueTasks).toHaveBeenCalledOnce();
    expect(cancelQueueTasks.mock.calls[0][0]).toHaveLength(101);
    wrapper.unmount();
  });

  it('asks for the queue silently, as the page shows a failed load itself', async () => {
    const wrapper = await mountQueue();

    expect(getQueueInfo).toHaveBeenCalledWith({ silent: true });
    wrapper.unmount();
  });

  it('stops polling while the tab is hidden and catches up when it returns', async () => {
    vi.useFakeTimers();
    try {
      const wrapper = await mountQueue();
      getQueueInfo.mockClear();

      setVisibility('hidden');
      await vi.advanceTimersByTimeAsync(20_000);
      expect(getQueueInfo).not.toHaveBeenCalled();

      setVisibility('visible');
      await vi.advanceTimersByTimeAsync(0);
      expect(getQueueInfo).toHaveBeenCalledOnce();

      await vi.advanceTimersByTimeAsync(5_100);
      expect(getQueueInfo.mock.calls.length).toBeGreaterThan(1);
      wrapper.unmount();
    } finally {
      vi.useRealTimers();
      vi.restoreAllMocks();
    }
  });

  it('starts no poll when the page is left during the first load', async () => {
    vi.useFakeTimers();
    try {
      let answerFirstLoad: (info: typeof queueInfo) => void = () => {};
      getQueueInfo.mockImplementationOnce(async () => new Promise((resolve) => (answerFirstLoad = resolve)));
      const wrapper = await mountQueue();
      wrapper.unmount();

      answerFirstLoad(queueInfo);
      await vi.advanceTimersByTimeAsync(20_000);

      expect(getQueueInfo).toHaveBeenCalledOnce();
    } finally {
      vi.useRealTimers();
    }
  });

  it('does not let a slow poll overwrite the result of a newer load', async () => {
    let answerSlowLoad: (info: typeof queueInfo) => void = () => {};
    const wrapper = await mountQueue();

    getQueueInfo.mockImplementationOnce(async () => new Promise((resolve) => (answerSlowLoad = resolve)));
    getQueueInfo.mockResolvedValueOnce({ ...queueInfo, paused: true });

    setVisibility('hidden');
    await flushPromises();
    setVisibility('visible');
    await flushPromises();
    setVisibility('hidden');
    await flushPromises();
    setVisibility('visible');
    await flushPromises();
    answerSlowLoad(queueInfo);
    await flushPromises();

    expect(wrapper.find('[data-testid="queue-health"]').text()).toBe('admin.settings.queue.health.paused');
    wrapper.unmount();
    vi.restoreAllMocks();
  });
});
