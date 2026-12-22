// Copyright 2025 Crow authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
import { mount } from '@vue/test-utils';
import type { Pipeline, PipelineLog as PipelineLogEntry } from '~/lib/api/types';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { MockInstance } from 'vitest';
import { nextTick, ref } from 'vue';
import PipelineLog from '../PipelineLog.vue';

const getLogs = vi.fn();
const streamLogs = vi.fn();
const loadPipeline = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getLogs, streamLogs }),
}));

vi.mock('~/store/pipelines', () => ({
  usePipelineStore: () => ({ loadPipeline }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify: vi.fn() }),
}));

vi.mock('vue-router', () => ({
  useRoute: () => ({ hash: '' }),
}));

function buildPipeline(state: string): Pipeline {
  return {
    id: 1,
    number: 1,
    workflows: [
      {
        id: 10,
        pid: 1,
        name: 'workflow',
        state,
        attempt: 1,
        children: [
          { id: 100, pid: 1, name: 'step', state, started: 1000, finished: state === 'running' ? undefined : 2000 },
        ],
      },
    ],
  } as unknown as Pipeline;
}

function logEntry(line: number, text = 'hi', type = 0): PipelineLogEntry {
  return { id: line, step_id: 100, time: 0, line, data: btoa(text), type };
}

function mountLog(state: string, pipeline = buildPipeline(state)) {
  return mount(PipelineLog, {
    props: { pipeline, stepId: 1 },
    shallow: true,
    global: {
      renderStubDefaultSlot: true,
      provide: {
        repo: ref({ id: 1, owner: 'owner', name: 'repo' }),
        'repo-permissions': ref({ push: true }),
      },
    },
  });
}

describe('pipeline log load states', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    getLogs.mockReset();
    streamLogs.mockReset();
    streamLogs.mockReturnValue({ close: vi.fn(), addEventListener: vi.fn() });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('shows a skeleton until the first lines arrive', async () => {
    let finishRequest = (_logs: PipelineLogEntry[]) => {};
    getLogs.mockReturnValue(
      new Promise((resolve) => {
        finishRequest = resolve;
      }),
    );
    const wrapper = mountLog('success');
    await nextTick();
    expect(wrapper.find('[role="status"]').attributes('aria-busy')).toBe('true');
    expect(wrapper.findComponent({ name: 'LogSkeleton' }).exists()).toBe(true);
    wrapper.unmount();
    finishRequest([]);
    await vi.advanceTimersByTimeAsync(0);
  });

  it('replaces the loading state with a retryable error when the request fails', async () => {
    getLogs.mockRejectedValueOnce(new Error('boom')).mockResolvedValue([logEntry(0, 'recovered')]);
    const wrapper = mountLog('failure');
    await vi.advanceTimersByTimeAsync(0);

    expect(wrapper.findComponent({ name: 'LogSkeleton' }).exists()).toBe(false);
    const error = wrapper.findComponent({ name: 'ErrorState' });
    expect(error.exists()).toBe(true);
    // Only the retry asks again: the failed request is not repeated behind the panel.
    await vi.advanceTimersByTimeAsync(20000);
    expect(getLogs).toHaveBeenCalledTimes(1);

    error.vm.$emit('retry');
    await vi.advanceTimersByTimeAsync(600);
    expect(getLogs).toHaveBeenCalledTimes(2);
    expect(wrapper.findComponent({ name: 'ErrorState' }).exists()).toBe(false);
    wrapper.unmount();
  });

  it('asks for the logs without the global error toast', async () => {
    getLogs.mockResolvedValue([logEntry(0)]);
    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);
    expect(getLogs).toHaveBeenCalledWith(1, 1, expect.anything(), { silent: true });
    wrapper.unmount();
  });
});

describe('pipeline log scroll controls', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    getLogs.mockReset();
    getLogs.mockResolvedValue([logEntry(0)]);
    streamLogs.mockReset();
    streamLogs.mockReturnValue({ close: vi.fn(), addEventListener: vi.fn() });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  async function scrollLog(wrapper: ReturnType<typeof mountLog>, scrollTop: number) {
    const element = wrapper.get('[data-testid="log-scroll"]').element as HTMLElement;
    Object.defineProperty(element, 'scrollHeight', { value: 1000, configurable: true });
    Object.defineProperty(element, 'clientHeight', { value: 300, configurable: true });
    element.scrollTop = scrollTop;
    element.dispatchEvent(new Event('scroll'));
    await vi.advanceTimersByTimeAsync(100);
  }

  function mountWithIssues() {
    return mount(PipelineLog, {
      props: { pipeline: buildPipeline('success'), stepId: 1 },
      shallow: true,
      global: {
        renderStubDefaultSlot: true,
        stubs: { LogIssueBar: { template: '<div />', computed: { hasIssues: () => true } } },
        provide: {
          repo: ref({ id: 1, owner: 'owner', name: 'repo' }),
          'repo-permissions': ref({ push: true }),
        },
      },
    });
  }

  it('leaves the menu alone while the log fits', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
    const wrapper = mountWithIssues();
    await vi.advanceTimersByTimeAsync(600);
    expect(wrapper.find('[data-testid="log-menu-scroll-top"]').exists()).toBe(false);
    wrapper.unmount();
    vi.unstubAllGlobals();
  });

  it('offers only the direction there is left to scroll from the phone menu, issues or not', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
    const wrapper = mountWithIssues();
    await vi.advanceTimersByTimeAsync(600);

    await scrollLog(wrapper, 0);
    expect(wrapper.get('[data-testid="log-menu-scroll-top"]').attributes('disabled')).toBe('true');
    expect(wrapper.get('[data-testid="log-menu-scroll-bottom"]').attributes('disabled')).toBe('false');

    await scrollLog(wrapper, 700);
    expect(wrapper.get('[data-testid="log-menu-scroll-top"]').attributes('disabled')).toBe('false');
    expect(wrapper.get('[data-testid="log-menu-scroll-bottom"]').attributes('disabled')).toBe('true');
    wrapper.unmount();
    vi.unstubAllGlobals();
  });
});

describe('pipeline log keyboard', () => {
  const goToNextIssue = vi.fn();
  let clientRects: MockInstance<Element['getClientRects']>;

  beforeEach(() => {
    goToNextIssue.mockClear();
    vi.useFakeTimers();
    getLogs.mockReset();
    getLogs.mockResolvedValue([logEntry(0, 'error: one', 1), logEntry(1, 'error: two', 1)]);
    streamLogs.mockReset();
    streamLogs.mockReturnValue({ close: vi.fn(), addEventListener: vi.fn() });
    // jsdom lays nothing out, so every element would count as hidden.
    clientRects = vi.spyOn(Element.prototype, 'getClientRects').mockReturnValue([{}] as unknown as DOMRectList);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  async function mountReady() {
    const wrapper = mount(PipelineLog, {
      props: { pipeline: buildPipeline('failure'), stepId: 1 },
      shallow: true,
      attachTo: document.body,
      global: {
        renderStubDefaultSlot: true,
        stubs: {
          Input: { template: '<input />' },
          LogIssueBar: { template: '<div />', methods: { goToNextIssue, goToPreviousIssue: vi.fn() } },
        },
        provide: {
          repo: ref({ id: 1, owner: 'owner', name: 'repo' }),
          'repo-permissions': ref({ push: true }),
        },
      },
    });
    await vi.advanceTimersByTimeAsync(600);
    return wrapper;
  }

  function press(init: KeyboardEventInit, target: EventTarget = document.body) {
    const event = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init });
    target.dispatchEvent(event);
    return event;
  }

  it('takes Ctrl+F from anywhere while the log is on screen and focuses the field', async () => {
    const wrapper = await mountReady();

    const event = press({ key: 'f', ctrlKey: true });
    expect(event.defaultPrevented).toBe(true);
    await nextTick();
    await nextTick();
    expect(document.activeElement).toBe(wrapper.find('[data-testid="log-search-input"]').element);
    wrapper.unmount();
  });

  it('leaves Ctrl+F to the browser when no log is on screen', async () => {
    const wrapper = await mountReady();
    clientRects.mockReturnValue([] as unknown as DOMRectList);

    expect(press({ key: 'f', ctrlKey: true }).defaultPrevented).toBe(false);
    wrapper.unmount();
  });

  describe('line navigation', () => {
    const lines = (wrapper: Awaited<ReturnType<typeof mountReady>>) =>
      wrapper.findAll<HTMLAnchorElement>('[data-log-line]').map((line) => line.element);
    const stops = (wrapper: Awaited<ReturnType<typeof mountReady>>) =>
      lines(wrapper).filter((line) => line.getAttribute('tabindex') === '0');

    beforeEach(() => {
      Element.prototype.scrollIntoView = vi.fn();
      getLogs.mockResolvedValue([logEntry(0, 'one'), logEntry(1, 'two'), logEntry(2, 'three')]);
    });

    async function mountFocused() {
      const wrapper = await mountReady();
      const region = wrapper.find<HTMLElement>('[data-testid="log-scroll"]').element;
      region.focus();
      return { wrapper, region };
    }

    it('keeps every line out of the tab order until the keys are used', async () => {
      const { wrapper } = await mountFocused();

      expect(lines(wrapper)).toHaveLength(3);
      expect(stops(wrapper)).toEqual([]);
      wrapper.unmount();
    });

    it('moves one focusable line with j and k, and then with the arrow keys', async () => {
      const { wrapper, region } = await mountFocused();
      const [first, second, third] = lines(wrapper);

      expect(press({ key: 'j' }, region).defaultPrevented).toBe(true);
      expect(document.activeElement).toBe(first);
      press({ key: 'j' }, first);
      expect(document.activeElement).toBe(second);
      press({ key: 'ArrowDown' }, second);
      expect(document.activeElement).toBe(third);
      press({ key: 'k' }, third);
      expect(document.activeElement).toBe(second);
      expect(stops(wrapper)).toEqual([second]);
      wrapper.unmount();
    });

    it('stops at the ends of the log', async () => {
      const { wrapper, region } = await mountFocused();
      const [first] = lines(wrapper);

      press({ key: 'j' }, region);
      press({ key: 'k' }, first);

      expect(document.activeElement).toBe(first);
      wrapper.unmount();
    });

    it('leaves the arrow keys to scroll the region until a line is active', async () => {
      const { wrapper, region } = await mountFocused();

      expect(press({ key: 'ArrowDown' }, region).defaultPrevented).toBe(false);
      expect(stops(wrapper)).toEqual([]);
      wrapper.unmount();
    });

    it('copies the permalink of the active line', async () => {
      const writeText = vi.fn().mockResolvedValue(undefined);
      vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } });
      const { wrapper, region } = await mountFocused();

      press({ key: 'j' }, region);
      press({ key: 'c' }, document.activeElement as HTMLElement);

      expect(writeText).toHaveBeenCalledWith(expect.stringMatching(/#L1$/));
      vi.unstubAllGlobals();
      wrapper.unmount();
    });

    it('leaves copying alone without an active line or with a modifier', async () => {
      const writeText = vi.fn().mockResolvedValue(undefined);
      vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } });
      const { wrapper, region } = await mountFocused();

      press({ key: 'c' }, region);
      press({ key: 'j' }, region);
      expect(press({ key: 'c', ctrlKey: true }, document.activeElement as HTMLElement).defaultPrevented).toBe(false);

      expect(writeText).not.toHaveBeenCalled();
      vi.unstubAllGlobals();
      wrapper.unmount();
    });
  });

  it('leaves the issue keys alone while typing', async () => {
    const wrapper = await mountReady();
    const input = document.createElement('input');
    document.body.append(input);

    expect(press({ key: ']' }, input).defaultPrevented).toBe(false);
    expect(goToNextIssue).not.toHaveBeenCalled();
    expect(press({ key: ']' }).defaultPrevented).toBe(true);
    expect(goToNextIssue).toHaveBeenCalledTimes(1);
    input.remove();
    wrapper.unmount();
  });
});

describe('pipeline log empty state', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    getLogs.mockReset();
    streamLogs.mockReset();
    streamLogs.mockReturnValue({ close: vi.fn(), addEventListener: vi.fn() });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('keeps completed logs accessible when a sibling workflow is declined', async () => {
    const pipeline = buildPipeline('success');
    pipeline.status = 'declined';
    pipeline.workflows![0].children[0].name = 'test';
    const deploy = buildPipeline('declined').workflows![0];
    deploy.id = 20;
    deploy.pid = 2;
    deploy.children = [{ ...deploy.children[0], id: 200, pid: 2, name: 'deploy', state: 'skipped' }];
    pipeline.workflows!.push(deploy);
    getLogs.mockResolvedValue([logEntry(0, 'Test passed')]);

    const wrapper = mountLog('success', pipeline);
    await vi.advanceTimersByTimeAsync(600);
    expect(getLogs).toHaveBeenCalled();
    expect(wrapper.text()).not.toContain('repo.pipeline.protected.declined');

    await wrapper.setProps({ stepId: 2 });
    await vi.advanceTimersByTimeAsync(600);
    expect(wrapper.text()).toContain('repo.pipeline.protected.declined');
    expect(wrapper.text()).not.toContain('repo.pipeline.actions.canceled');

    getLogs.mockClear();
    await wrapper.setProps({ stepId: 1 });
    await vi.advanceTimersByTimeAsync(600);
    expect(getLogs).toHaveBeenCalled();
    expect(wrapper.text()).not.toContain('repo.pipeline.protected.declined');
    expect(wrapper.text()).not.toContain('repo.pipeline.loading');
    wrapper.unmount();
  });

  it('shows pipeline-level rejection without requesting logs', async () => {
    const wrapper = mountLog('declined');
    await vi.advanceTimersByTimeAsync(600);
    expect(wrapper.text()).toContain('repo.pipeline.protected.declined');
    expect(getLogs).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it('says a finished step stored no log straight away, with its exit code and a rerun', async () => {
    getLogs.mockResolvedValue([]);
    const pipeline = buildPipeline('failure');
    pipeline.workflows![0].children[0].exit_code = 1;

    const wrapper = mountLog('failure', pipeline);
    await vi.advanceTimersByTimeAsync(600); // let the debounced flush run

    expect(wrapper.text()).not.toContain('repo.pipeline.waiting_for_logs');
    expect(wrapper.find('[data-testid="log-empty"]').attributes('title')).toBe('repo.pipeline.no_logs');
    expect(wrapper.find('[data-testid="log-empty"]').attributes('description')).toBeDefined();
    expect(wrapper.find('[data-testid="log-empty-rerun"]').exists()).toBe(true);

    wrapper.unmount();
  });

  it('never offers a rerun without the permission for it', async () => {
    getLogs.mockResolvedValue([]);

    const wrapper = mount(PipelineLog, {
      props: { pipeline: buildPipeline('failure'), stepId: 1 },
      shallow: true,
      global: {
        renderStubDefaultSlot: true,
        provide: { repo: ref({ id: 1, owner: 'owner', name: 'repo' }), 'repo-permissions': ref({ push: false }) },
      },
    });
    await vi.advanceTimersByTimeAsync(600);

    expect(wrapper.find('[data-testid="log-empty"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="log-empty-rerun"]').exists()).toBe(false);

    wrapper.unmount();
  });

  it('picks up logs that are persisted after the view was opened', async () => {
    getLogs.mockResolvedValueOnce([]).mockResolvedValue([logEntry(0)]);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);
    expect(getLogs).toHaveBeenCalledTimes(1);

    // first retry of the backoff
    await vi.advanceTimersByTimeAsync(1600);
    await nextTick();

    expect(getLogs).toHaveBeenCalledTimes(2);
    expect(wrapper.text()).not.toContain('repo.pipeline.waiting_for_logs');
    expect(wrapper.find('[data-testid="log-empty"]').exists()).toBe(false);

    wrapper.unmount();
  });

  it('still reports missing logs once the retries are exhausted', async () => {
    getLogs.mockResolvedValue([]);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(20000);
    await nextTick();

    expect(wrapper.find('[data-testid="log-empty"]').exists()).toBe(true);
    expect(wrapper.text()).not.toContain('repo.pipeline.waiting_for_logs');

    wrapper.unmount();
  });

  it('reopens the log stream of a live step once the browser has given up on it', async () => {
    getLogs.mockResolvedValue([]);
    vi.stubGlobal('EventSource', { CLOSED: 2 });
    const source = Object.assign(new EventTarget(), { close: vi.fn(), readyState: 2 });
    streamLogs.mockReturnValue(source);

    const wrapper = mountLog('running');
    await vi.advanceTimersByTimeAsync(600);
    expect(streamLogs).toHaveBeenCalledTimes(1);

    source.dispatchEvent(new Event('error'));
    await vi.advanceTimersByTimeAsync(5000);
    expect(streamLogs).toHaveBeenCalledTimes(2);

    wrapper.unmount();
    vi.unstubAllGlobals();
  });

  it('reads the pipeline again when the server ends the log stream', async () => {
    getLogs.mockResolvedValue([]);
    loadPipeline.mockReset();
    loadPipeline.mockResolvedValue(undefined);
    vi.stubGlobal('EventSource', { CLOSED: 2 });
    const source = Object.assign(new EventTarget(), { close: vi.fn(), readyState: 1 });
    streamLogs.mockReturnValue(source);

    const wrapper = mountLog('running');
    await vi.advanceTimersByTimeAsync(600);
    expect(streamLogs).toHaveBeenCalledTimes(1);

    // a network error is no end of the stream
    source.dispatchEvent(new Event('error'));
    expect(loadPipeline).not.toHaveBeenCalled();

    source.dispatchEvent(new MessageEvent('error', { data: 'eof' }));
    expect(source.close).toHaveBeenCalledOnce();
    expect(loadPipeline).toHaveBeenCalledWith(1, 1, { silent: true });

    // the step still runs on the page, so its stream comes back
    await vi.advanceTimersByTimeAsync(5000);
    expect(streamLogs).toHaveBeenCalledTimes(2);

    wrapper.unmount();
    vi.unstubAllGlobals();
  });

  it('keeps waiting for a running step without falling back to the missing state', async () => {
    getLogs.mockResolvedValue([]);

    const wrapper = mountLog('running');
    await vi.advanceTimersByTimeAsync(20000);
    await nextTick();

    expect(streamLogs).toHaveBeenCalledTimes(1);
    expect(wrapper.text()).toContain('repo.pipeline.waiting_for_logs');
    expect(wrapper.find('[data-testid="log-empty"]').exists()).toBe(false);

    wrapper.unmount();
  });
});

describe('pipeline log command folding', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    localStorage.clear();
    getLogs.mockReset();
    streamLogs.mockReset();
    streamLogs.mockReturnValue({ close: vi.fn(), addEventListener: vi.fn() });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  const tracedLogs = [
    logEntry(0, 'cloning'),
    logEntry(1, '+ go build ./...'),
    logEntry(2, 'building'),
    logEntry(3, '+ go test ./...'),
    logEntry(4, 'testing'),
  ];

  it('renders compact headers for short commands without repeating their trace lines', async () => {
    getLogs.mockResolvedValue(tracedLogs);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);
    await nextTick();

    const headers = wrapper.findAll('[data-log-section]');
    expect(headers).toHaveLength(2);
    expect(headers[0].text()).toContain('go build ./...');
    expect(headers[1].text()).toContain('go test ./...');
    expect(wrapper.findAll('button[data-log-section]')).toHaveLength(0);
    expect(wrapper.text()).not.toContain('+ go build ./...');
    expect(wrapper.text()).toContain('building');

    wrapper.unmount();
  });

  it('numbers command headers so the gutter never skips a line', async () => {
    getLogs.mockResolvedValue(tracedLogs);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);
    await nextTick();

    const gutter = wrapper.findAll('a[id^="L"]');
    expect(gutter.map((cell) => cell.text())).toEqual(['1', '2', '3', '4', '5']);
    expect(gutter[1].attributes('id')).toBe('L2');
    expect(gutter[1].attributes('href')).toBe('#L2');

    wrapper.unmount();
  });

  it('lays command headers out on the same subgrid as their output', async () => {
    getLogs.mockResolvedValue(tracedLogs);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);
    await nextTick();

    const header = wrapper.findAll('[data-log-section]')[0].element.parentElement!;
    const grid = wrapper.find('.auto-rows-min');
    expect(header.className).toContain('grid-cols-subgrid');
    expect(header.className).toContain('col-span-3');
    expect(grid.classes()).toContain('grid-cols-[3rem_min-content_minmax(0,1fr)]');
    expect(grid.classes()).toContain('md:grid-cols-[4rem_min-content_minmax(0,1fr)]');
    expect(wrapper.findAll('[data-log-section]')[0].classes()).toContain('min-w-0');

    wrapper.unmount();
  });

  it('scrolls ordinary lines sideways when wrapping is off, but keeps issue lines wrapped', async () => {
    localStorage.setItem('crow-log-wrap-lines', 'false');
    getLogs.mockResolvedValue([
      logEntry(0, `ok ${'package/'.repeat(30)}`),
      { ...logEntry(1, 'FAIL boom'), type: 'error' },
    ]);

    const wrapper = mountLog('failure');
    await vi.advanceTimersByTimeAsync(600);
    await nextTick();

    const texts = wrapper.findAll('[data-log-row] > span:last-child');
    expect(texts[0].classes()).toContain('whitespace-pre');
    expect(texts[1].classes()).toContain('whitespace-pre-wrap');

    localStorage.removeItem('crow-log-wrap-lines');
    wrapper.unmount();
  });

  it('wraps long command headers instead of truncating them', async () => {
    getLogs.mockResolvedValue([logEntry(0, `+ command ${'argument'.repeat(30)}`), logEntry(1, 'done')]);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);
    await nextTick();

    const command = wrapper.find('[data-log-section] > span');
    expect(command.classes()).toContain('whitespace-pre-wrap');
    expect(command.classes()).toContain('wrap-anywhere');
    expect(command.classes()).not.toContain('truncate');

    wrapper.unmount();
  });

  it('hides only the lines of the section that was collapsed', async () => {
    getLogs.mockResolvedValue([
      logEntry(0, 'cloning'),
      logEntry(1, '+ go build ./...'),
      logEntry(2, 'building'),
      logEntry(3, 'compiling'),
      logEntry(4, 'linking'),
      logEntry(5, 'done'),
      logEntry(6, '+ go test ./...'),
      logEntry(7, 'testing'),
    ]);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);
    await nextTick();

    await wrapper.findAll('button[data-log-section]')[0].trigger('click');

    expect(wrapper.text()).not.toContain('building');
    expect(wrapper.text()).toContain('testing');
    // the lines before the first command are never folded away
    expect(wrapper.text()).toContain('cloning');
    expect(wrapper.findAll('button[data-log-section]')).toHaveLength(1);
    expect(wrapper.findAll('[data-log-section]')).toHaveLength(2);

    wrapper.unmount();
  });

  it('renders every line ungrouped when folding is turned off', async () => {
    localStorage.setItem('crow:log-fold-commands', 'false');
    getLogs.mockResolvedValue(tracedLogs);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);
    await nextTick();

    expect(wrapper.findAll('[data-log-section]')).toHaveLength(0);
    expect(wrapper.text()).toContain('+ go build ./...');

    wrapper.unmount();
  });

  it('reports how long a command ran up to the start of the next one', async () => {
    getLogs.mockResolvedValue([
      { ...logEntry(0, '+ sleep 5'), time: 1 },
      { ...logEntry(1, '+ echo done'), time: 6 },
      { ...logEntry(2, 'done'), time: 6 },
    ]);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);
    await nextTick();

    // The duration sits in the time column, before the command, like a line's timestamp.
    expect(wrapper.findAll('[data-log-section]')[0].element.previousElementSibling?.textContent).toContain('5s');

    wrapper.unmount();
  });
});

describe('pipeline log step header', () => {
  beforeEach(() => {
    getLogs.mockReset();
    getLogs.mockResolvedValue([]);
    streamLogs.mockReset();
    streamLogs.mockReturnValue({ close: vi.fn(), addEventListener: vi.fn() });
  });

  it('claims no exit code for a step that is still running', () => {
    const pipeline = buildPipeline('running');
    pipeline.workflows![0].children[0].exit_code = 0;

    const wrapper = mountLog('running', pipeline);

    expect(wrapper.text()).not.toContain('repo.pipeline.exit_code');
    wrapper.unmount();
  });

  it('claims no exit code for a step that never ran', () => {
    const pipeline = buildPipeline('skipped');
    pipeline.workflows![0].children[0].exit_code = 0;

    const wrapper = mountLog('skipped', pipeline);

    expect(wrapper.text()).not.toContain('repo.pipeline.exit_code');
    wrapper.unmount();
  });

  it('shows the exit code once the step ended', () => {
    const pipeline = buildPipeline('failure');
    pipeline.workflows![0].children[0].exit_code = 1;

    const wrapper = mountLog('failure', pipeline);

    expect(wrapper.text()).toContain('repo.pipeline.exit_code');
    wrapper.unmount();
  });
});

describe('pipeline log landing position', () => {
  const scrollIntoView = vi.fn();

  function logScroller(wrapper: ReturnType<typeof mountLog>) {
    return wrapper.find('[data-testid="log-scroll"]').element as HTMLElement;
  }

  beforeEach(() => {
    vi.useFakeTimers();
    getLogs.mockReset();
    scrollIntoView.mockReset();
    vi.spyOn(Element.prototype, 'scrollIntoView').mockImplementation(function scrollSpy(this: Element, options) {
      scrollIntoView(this.id, options);
    });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const FAILED_LOG = [logEntry(0, 'compiling'), logEntry(1, '--- FAIL: TestLimiter (0.1s)'), logEntry(2, 'FAIL')];

  it('opens a failed step with its first error line selected', async () => {
    getLogs.mockResolvedValue(FAILED_LOG);

    const wrapper = mountLog('failure');
    await vi.advanceTimersByTimeAsync(600);

    expect(wrapper.find('[data-active-issue]').text()).toContain('--- FAIL: TestLimiter');
    expect(wrapper.findComponent({ name: 'LogIssueBar' }).props('activeLine')).toBe(2);
    wrapper.unmount();
  });

  const EXPLAINED_LOG = [
    logEntry(0, 'compiling'),
    logEntry(1, '--- FAIL: TestLimiter (0.1s)'),
    logEntry(2, '    limiter_test.go:88: expected 429, got 200'),
    logEntry(3, 'ERROR pkg/ratelimit'),
    logEntry(4, 'FAIL'),
  ];

  it('marks the line that explains the failure and has the issue navigator land on it', async () => {
    getLogs.mockResolvedValue(EXPLAINED_LOG);

    const wrapper = mountLog('failure');
    await vi.advanceTimersByTimeAsync(600);

    const marked = wrapper.findAll('[data-log-root-cause]');
    expect(marked).toHaveLength(1);
    expect(wrapper.find('[data-active-issue]').text()).toContain('limiter_test.go:88');
    expect(wrapper.find('[data-active-issue] [data-log-root-cause]').exists()).toBe(true);
    const bar = wrapper.findComponent({ name: 'LogIssueBar' });
    expect(bar.props('activeLine')).toBe(3);
    expect(bar.props('lines').find((line: { rootCause?: boolean }) => line.rootCause)?.number).toBe(3);
    wrapper.unmount();
  });

  it('marks the first error when nothing explains it', async () => {
    getLogs.mockResolvedValue(FAILED_LOG);

    const wrapper = mountLog('failure');
    await vi.advanceTimersByTimeAsync(600);

    expect(wrapper.find('[data-active-issue] [data-log-root-cause]').exists()).toBe(true);
    wrapper.unmount();
  });

  it('blames nothing in a step that did not fail', async () => {
    getLogs.mockResolvedValue(EXPLAINED_LOG);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);

    expect(wrapper.find('[data-log-root-cause]').exists()).toBe(false);
    wrapper.unmount();
  });

  it('places that line near the top of the view, with some output above it', async () => {
    getLogs.mockResolvedValue(FAILED_LOG);
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function rect(this: Element) {
      return { top: this.id === 'L2' ? 500 : 100 } as DOMRect;
    });

    const wrapper = mountLog('failure');
    await vi.advanceTimersByTimeAsync(600);

    expect(logScroller(wrapper).scrollTop).toBe(344);
    wrapper.unmount();
  });

  it('leaves a step that passed at the top of its log', async () => {
    getLogs.mockResolvedValue(FAILED_LOG);

    const wrapper = mountLog('success');
    await vi.advanceTimersByTimeAsync(600);

    expect(wrapper.find('[data-active-issue]').exists()).toBe(false);
    expect(logScroller(wrapper).scrollTop).toBe(0);
    wrapper.unmount();
  });

  it('does not move the reader again when the same step reloads', async () => {
    getLogs.mockResolvedValue(FAILED_LOG);
    const pipeline = buildPipeline('failure');

    const wrapper = mountLog('failure', pipeline);
    await vi.advanceTimersByTimeAsync(600);
    logScroller(wrapper).scrollTop = 123;

    const reloaded = buildPipeline('failure');
    reloaded.workflows![0].children[0].state = 'error';
    await wrapper.setProps({ pipeline: reloaded });
    await vi.advanceTimersByTimeAsync(600);

    expect(getLogs).toHaveBeenCalledTimes(2);
    expect(logScroller(wrapper).scrollTop).toBe(123);
    wrapper.unmount();
  });
});
