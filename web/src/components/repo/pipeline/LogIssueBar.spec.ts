import { mount } from '@vue/test-utils';
import type { IssueLogLine } from '~/lib/log-issues';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import LogIssueBar from './LogIssueBar.vue';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify: vi.fn() }),
}));

// Icon reads the stored theme at module load, which has no window to read from here.
vi.mock('~/compositions/useTheme', () => ({
  useTheme: () => ({ theme: ref('light'), storeTheme: ref('auto') }),
}));

const passThrough = defineComponent({
  setup:
    (_, { slots }) =>
    () =>
      h('div', slots.default?.()),
});

const global = {
  stubs: {
    Icon: true,
    TooltipProvider: passThrough,
    Tooltip: passThrough,
    TooltipTrigger: passThrough,
    TooltipContent: passThrough,
  },
  mocks: {
    $t: (key: string, named?: Record<string, unknown>) => (named ? `${key}:${JSON.stringify(named)}` : key),
  },
};

function lines(...types: IssueLogLine['type'][]): IssueLogLine[] {
  return types.map((type, index) => ({ index, number: index + 1, text: `line ${index + 1}`, type }));
}

function mountBar(...types: IssueLogLine['type'][]) {
  return mount(LogIssueBar, { props: { lines: lines(...types) }, global });
}

type Bar = ReturnType<typeof mountBar>;

/** The severity chips, which are the only buttons in the bar carrying a pressed state. */
function chip(bar: Bar, severity: 'error' | 'warning') {
  return bar.findAll('button[aria-pressed]').find((button) => button.text().includes(severity))!;
}

function listedNumbers(bar: Bar): string[] {
  return bar.findAll('[data-log-issue-number]').map((number) => number.text());
}

describe('logIssueBar failure explanations', () => {
  const failed: IssueLogLine[] = [
    { index: 0, number: 1, text: '--- FAIL: TestLimiter (0.32s)\n', type: 'error' },
    {
      index: 1,
      number: 2,
      text: '    limiter_test.go:88: got <span class="ansi-red-fg">&lt;nil&gt;</span>\n',
      type: null,
    },
    { index: 2, number: 3, text: 'exit status 1\n', type: null },
    { index: 3, number: 4, text: 'Error: boom\n', type: 'error' },
    { index: 4, number: 5, text: '    limiter_test.go:90: unrelated\n', type: null },
  ];

  it('shows the assertion under a failed test, and nothing under other issues', async () => {
    const bar = mount(LogIssueBar, { props: { lines: failed }, global });
    await bar.find('button[aria-expanded]').trigger('click');

    const explanations = bar.findAll('[data-log-issue-explanation]');
    expect(explanations).toHaveLength(1);
    expect(explanations[0].text()).toBe('limiter_test.go:88: got <nil>');
    expect(bar.findAll('[data-log-issue-entry]')).toHaveLength(2);
  });
});

describe('logIssueBar', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it('lists and walks the issues in log order, whatever their severity', async () => {
    const wrapper = mountBar('warning', null, 'error', null, 'warning', null, 'error');
    await wrapper.find('[aria-expanded]').trigger('click');
    expect(listedNumbers(wrapper)).toEqual(['1', '3', '5', '7']);

    await wrapper.find('[data-log-issue-next]').trigger('click');
    expect(wrapper.emitted('jump')?.at(-1)).toEqual([3]);
  });

  it('counts a repeated message once, so the position agrees with the list and the summary', async () => {
    const repeated = lines('error', null, 'error', null, 'error', null, 'warning', null, 'warning').map((line) => ({
      ...line,
      text: line.number === 5 ? 'other' : line.type === 'warning' ? 'slow' : 'same',
    }));
    const wrapper = mount(LogIssueBar, { props: { lines: repeated }, global });

    expect(wrapper.find('[data-log-issue-position]').text()).toBe(
      'repo.pipeline.issues.position:{"current":1,"total":3}',
    );
    await wrapper.find('[aria-expanded]').trigger('click');
    expect(wrapper.findAll('[data-log-issue-entry]')).toHaveLength(3);
    expect(chip(wrapper, 'error').text()).toContain('"count":2');
    expect(chip(wrapper, 'warning').text()).toContain('"count":1');

    await wrapper.find('[data-log-issue-next]').trigger('click');
    await wrapper.find('[data-log-issue-next]').trigger('click');
    expect(wrapper.emitted('jump')).toEqual([[5], [7]]);
  });

  it('stays on an issue while the log sits on a later occurrence of it', async () => {
    const repeated = lines('error', null, 'error', null, 'error').map((line) => ({
      ...line,
      text: line.number === 5 ? 'other' : 'same',
    }));
    const wrapper = mount(LogIssueBar, { props: { lines: repeated }, global });

    await wrapper.setProps({ activeLine: 3 });
    expect(wrapper.find('[data-log-issue-position]').text()).toContain('"current":1');
  });

  it('steps through the issues from the outside, so the log can bind keys to it', async () => {
    const bar = mountBar('error', 'warning');
    (bar.vm as unknown as { goToNextIssue: () => void }).goToNextIssue();
    (bar.vm as unknown as { goToPreviousIssue: () => void }).goToPreviousIssue();
    expect(bar.emitted('jump')).toEqual([[2], [1]]);
  });

  it('states the position in words', () => {
    const bar = mountBar('error', 'warning');
    expect(bar.find('[data-log-issue-position]').text()).toBe('repo.pipeline.issues.position:{"current":1,"total":2}');
  });

  it('calls everything an issue, whatever the severity it lands on', async () => {
    const bar = mountBar('error', null, 'error', null, 'warning');
    const label = (selector: string) => bar.find(selector).attributes('aria-label');

    await bar.find('[data-log-issue-next]').trigger('click');
    expect(label('[data-log-issue-prev]')).toBe('repo.pipeline.issues.previous');
    expect(label('[data-log-issue-next]')).toBe('repo.pipeline.issues.next');
  });

  it('disables a button with nothing in its direction, while the keys still wrap around', async () => {
    const bar = mountBar('error', null, 'error');
    expect(bar.find('[data-log-issue-prev]').attributes('disabled')).toBeDefined();
    expect(bar.find('[data-log-issue-next]').attributes('disabled')).toBeUndefined();

    (bar.vm as unknown as { goToPreviousIssue: () => void }).goToPreviousIssue();
    await bar.vm.$nextTick();

    expect(bar.emitted('jump')).toEqual([[3]]);
    expect(bar.find('[data-log-issue-next]').attributes('disabled')).toBeDefined();
  });

  it('renders nothing when the step logged no warning or error', () => {
    const wrapper = mountBar(null, null);

    expect(wrapper.find('[data-log-issues]').exists()).toBe(false);
  });

  it('hides warning entries when the warning chip is switched off', async () => {
    const wrapper = mountBar('error', 'warning', 'error');
    await wrapper.find('[aria-expanded]').trigger('click');
    expect(listedNumbers(wrapper)).toEqual(['1', '2', '3']);

    await chip(wrapper, 'warning').trigger('click');

    expect(listedNumbers(wrapper)).toEqual(['1', '3']);
  });

  it('brings the warnings back when the chip is switched on again', async () => {
    const wrapper = mountBar('error', 'warning');
    await wrapper.find('[aria-expanded]').trigger('click');

    await chip(wrapper, 'warning').trigger('click');
    await chip(wrapper, 'warning').trigger('click');

    expect(listedNumbers(wrapper)).toEqual(['1', '2']);
  });

  it('allows hiding both severities and restoring one', async () => {
    const wrapper = mountBar('error', 'warning');
    await wrapper.find('[aria-expanded]').trigger('click');

    await chip(wrapper, 'warning').trigger('click');
    await chip(wrapper, 'error').trigger('click');

    expect(listedNumbers(wrapper)).toEqual([]);
    expect(wrapper.find('[data-log-issue-next]').exists()).toBe(false);
    expect(JSON.parse(localStorage.getItem('crow:log-issue-severities')!)).toEqual(['warning', 'error']);

    await chip(wrapper, 'warning').trigger('click');
    expect(listedNumbers(wrapper)).toEqual(['2']);
  });

  it('remembers the choice, so "errors only" survives a step switch', async () => {
    const wrapper = mountBar('error', 'warning');
    await wrapper.find('[aria-expanded]').trigger('click');

    await chip(wrapper, 'warning').trigger('click');

    expect(JSON.parse(localStorage.getItem('crow:log-issue-severities')!)).toEqual(['warning']);
  });

  it('applies a remembered choice on mount', async () => {
    localStorage.setItem('crow:log-issue-severities', JSON.stringify(['warning']));

    const wrapper = mountBar('error', 'warning');
    await wrapper.find('[aria-expanded]').trigger('click');

    expect(listedNumbers(wrapper)).toEqual(['1']);
  });

  it('tells the log which line to scroll to when an entry is picked', async () => {
    const wrapper = mountBar(null, 'error');
    await wrapper.find('[aria-expanded]').trigger('click');

    await wrapper.findAll('[data-log-issue-entry]')[0].trigger('click');

    expect(wrapper.emitted('jump')).toEqual([[2]]);
  });

  it('follows the line the log selected, so the next issue is the one after it', async () => {
    const wrapper = mount(LogIssueBar, { props: { lines: lines('error', null, 'error', null, 'error') }, global });
    await wrapper.setProps({ activeLine: 3 });

    await wrapper.find('[data-log-issue-next]').trigger('click');

    expect(wrapper.emitted('jump')).toEqual([[5]]);
  });

  it('lists a repeated message once, with its count, and walks through its occurrences', async () => {
    const repeated = lines('error', null, 'error', null, 'error').map((line) => ({
      ...line,
      text: line.number === 5 ? 'other' : 'same',
    }));
    const wrapper = mount(LogIssueBar, { props: { lines: repeated }, global });
    await wrapper.find('[aria-expanded]').trigger('click');

    expect(listedNumbers(wrapper)).toEqual(['1', '5']);
    expect(wrapper.find('[data-log-issue-count]').text()).toContain('"count":2');

    await wrapper.findAll('[data-log-issue-entry]')[0].trigger('click');
    await wrapper.findAll('[data-log-issue-entry]')[0].trigger('click');
    expect(wrapper.emitted('jump')).toEqual([[3], [1]]);
  });

  it('gives the log its room back while the list is hidden from outside', async () => {
    const wrapper = mountBar('error');
    await wrapper.find('[aria-expanded]').trigger('click');
    expect(wrapper.find('[data-log-issue-list]').exists()).toBe(true);

    await wrapper.setProps({ listHidden: true });
    expect(wrapper.find('[data-log-issue-list]').exists()).toBe(false);
  });

  it('skips hidden severities when stepping to the next issue', async () => {
    const wrapper = mountBar('error', 'warning', 'error');
    await wrapper.find('[aria-expanded]').trigger('click');
    await chip(wrapper, 'warning').trigger('click');

    await wrapper.find('[data-log-issue-next]').trigger('click');

    expect(wrapper.emitted('jump')).toEqual([[3]]);
  });

  it('counts the marked root cause as an entry of its own and lands on it', async () => {
    const failed: IssueLogLine[] = [
      { index: 0, number: 1, text: '--- FAIL: TestA', type: 'error' },
      { index: 1, number: 2, text: '    a_test.go:8: want 1', type: null, rootCause: true },
      { index: 2, number: 3, text: 'FAIL', type: 'error' },
    ];
    const wrapper = mount(LogIssueBar, { props: { lines: failed, activeLine: 2 }, global });

    expect(wrapper.find('[data-log-issue-position]').text()).toContain('"current":1');
    await wrapper.find('[data-log-issue-position]').trigger('click');
    expect(wrapper.findAll('[data-log-issue-number]')[0].text()).toBe('2');
    wrapper.unmount();
  });
});
