import type { PipelineStatus, PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import { createI18n } from 'vue-i18n';
import PipelineGraphBlock from '../PipelineGraphBlock.vue';
import PipelineGraphStepCard from '../PipelineGraphStepCard.vue';
import en from '~/assets/locales/en.json';
import { buildGraphBlocks } from '~/lib/pipeline-graph-model';
import type { GraphBlock, GraphCell } from '~/lib/pipeline-graph-model';

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

function step(
  pid: number,
  name: string,
  state: PipelineStatus,
  dependsOn: string[] = [],
  extra: Partial<PipelineStep> = {},
): PipelineStep {
  return {
    id: pid,
    uuid: `step-${pid}`,
    pipeline_id: 1,
    pid,
    ppid: 1,
    name,
    state,
    exit_code: 0,
    depends_on: dependsOn,
    original_step_id: 0,
    attempt: 1,
    started: 100,
    finished: state === 'running' || state === 'pending' ? undefined : 165,
    ...extra,
  };
}

function workflow(pid: number, name: string, children: PipelineStep[], extra: Partial<PipelineWorkflow> = {}) {
  return {
    id: pid,
    pipeline_id: 1,
    pid,
    name,
    pipeline_name: name,
    state: 'failure' as PipelineStatus,
    original_workflow_id: 0,
    attempt: 1,
    children,
    ...extra,
  };
}

function failedBlock(): GraphBlock {
  const wf = workflow(
    1,
    'test',
    [
      step(11, 'clone', 'success'),
      step(12, 'deps', 'success', ['clone']),
      step(13, 'lint', 'success', ['deps']),
      step(14, 'unit', 'success', ['deps']),
      step(15, 'sqlite', 'failure', ['deps']),
      step(16, 'report', 'running', ['sqlite']),
      step(17, 'notify', 'pending', ['report']),
    ],
    { state: 'failure' },
  );
  const wfBuild = workflow(2, 'build', [step(21, 'b', 'success')], { state: 'success' });
  const blocks = buildGraphBlocks([wfBuild, { ...wf, depends_on: ['build'] }], 'failure');
  return blocks.find((b) => b.name === 'test') as GraphBlock;
}

function mountBlock(block: GraphBlock, props: Record<string, unknown> = {}) {
  return mount(PipelineGraphBlock, {
    props: {
      block,
      collapsed: false,
      selectedStepId: null,
      dimmed: () => false,
      highlightedEdges: new Set<string>(),
      now: 200,
      ...props,
    },
    global: { plugins: [i18n] },
  });
}

function cardFor(
  state: PipelineStatus,
  name = 'x',
  extra: Partial<PipelineStep> = {},
  workflowExtra: Partial<PipelineWorkflow> = {},
) {
  const block = buildGraphBlocks([workflow(1, 'w', [step(1, name, state, [], extra)], workflowExtra)], 'running')[0];
  const cell: GraphCell = block.variants[0].cells[0];
  return mount(PipelineGraphStepCard, {
    props: { cell, selected: false, dimmed: false, now: 200 },
    global: { plugins: [i18n] },
  });
}

function gateBlock(matrix = false): GraphBlock {
  const gate = { state: 'blocked' as PipelineStatus, approval_state: 'pending' as const, approval_users: ['pat-s'] };
  const workflows = matrix
    ? [
        workflow(1, 'deploy-a', [step(11, 'rollout', 'pending')], {
          ...gate,
          pipeline_name: 'deploy',
          environ: { REGION: 'eu' },
        }),
        workflow(2, 'deploy-b', [step(21, 'rollout', 'pending')], {
          ...gate,
          pipeline_name: 'deploy',
          environ: { REGION: 'us' },
        }),
      ]
    : [workflow(1, 'deploy', [step(11, 'rollout', 'pending')], gate)];
  return buildGraphBlocks(workflows, 'blocked')[0];
}

const approval = { repoId: 87, pipelineNumber: 3, canApprove: () => true };

describe('pipelineGraphBlock', () => {
  it('renders header with name, step counts and failed badge', () => {
    const wrapper = mountBlock(failedBlock());
    const header = wrapper.find('[data-testid="graph-block-header"]');
    expect(header.text()).toContain('test');
    expect(header.text()).toContain('5/7 steps');
    expect(header.text()).toContain('1 failed');
    expect(header.find('svg[role="img"]').exists()).toBe(true);
  });

  it('renders a needs chip per need with a state icon', () => {
    const wrapper = mountBlock(failedBlock());
    const chips = wrapper.findAll('[data-testid="graph-need"]');
    expect(chips).toHaveLength(1);
    expect(chips[0].text()).toContain('build');
    expect(chips[0].text()).toContain('needs');
    expect(chips[0].find('svg').exists()).toBe(true);
  });

  it('renders only the header when collapsed and emits toggle on click', async () => {
    const wrapper = mountBlock(failedBlock(), { collapsed: true });
    expect(wrapper.findAll('button[data-state]')).toHaveLength(0);
    await wrapper.find('[data-testid="graph-block-header"]').trigger('click');
    expect(wrapper.emitted('toggle')).toHaveLength(1);
  });

  it('renders one path per edge with kind classes and highlight', () => {
    const block = buildGraphBlocks(
      [
        workflow(1, 'w', [
          step(1, 'build', 'failure'),
          step(2, 'test', 'running', ['build']),
          step(3, 'deploy', 'skipped', ['build'], { started: undefined, finished: undefined }),
        ]),
      ],
      'failure',
    )[0];
    const edges = block.variants[0].edges;
    expect(edges.length).toBeGreaterThan(0);
    const wrapper = mountBlock(block);
    expect(wrapper.findAll('svg path[data-edge]')).toHaveLength(edges.length);

    const running = edges.find((e) => e.kind === 'running');
    const failure = edges.find((e) => e.kind === 'failure');
    expect(running).toBeDefined();
    expect(failure).toBeDefined();
    if (running) {
      expect(wrapper.find(`[data-edge="${running.from}-${running.to}"]`).classes()).toContain('edge-running');
    }
    if (failure) {
      expect(wrapper.find(`[data-edge="${failure.from}-${failure.to}"]`).classes()).toContain('edge-failure');
    }
    const first = edges[0];
    const key = `${first.from}-${first.to}`;
    const highlighted = mountBlock(block, { highlightedEdges: new Set([key]) });
    expect(highlighted.find(`[data-edge="${key}"]`).classes()).toContain('edge-highlight');
  });

  it('routes a skip-column edge around a card between its ends', () => {
    const block = buildGraphBlocks(
      [
        workflow(
          1,
          'w',
          [
            step(1, 'build', 'success'),
            step(2, 'deps', 'success'),
            step(3, 'lint', 'success', ['build']),
            step(4, 'test', 'success', ['deps']),
            step(5, 'package', 'success', ['build', 'test']),
          ],
          { state: 'success' },
        ),
      ],
      'success',
    )[0];
    const wrapper = mountBlock(block);
    // Build (0,0) -> package (2,1) drops to a lane instead of running behind lint at (1,0).
    expect(wrapper.find('[data-edge="1-5"]').attributes('d')).toMatch(/^M152 19H161Q168 19 168 26V89/);
    expect(wrapper.find('[data-edge="1-3"]').attributes('d')).toBe('M152 19H184');
  });

  it('dims every edge but the highlighted ones when edges are dimmed', () => {
    const block = failedBlock();
    const keys = block.variants[0].edges.map((e) => `${e.from}-${e.to}`);
    const plain = mountBlock(block);
    expect(plain.findAll('.edge-dimmed')).toHaveLength(0);

    const wrapper = mountBlock(block, { edgesDimmed: true, highlightedEdges: new Set([keys[0]]) });
    expect(wrapper.find(`[data-edge="${keys[0]}"]`).classes()).not.toContain('edge-dimmed');
    for (const key of keys.slice(1)) {
      expect(wrapper.find(`[data-edge="${key}"]`).classes()).toContain('edge-dimmed');
    }
  });

  it('renders one labelled section per matrix variant', () => {
    const wfs = [
      workflow(1, 'test', [step(11, 'a', 'success')], { environ: { GO: '1.21' } }),
      workflow(2, 'test', [step(21, 'a', 'success')], { environ: { GO: '1.22' } }),
    ];
    const block = buildGraphBlocks(wfs, 'success')[0];
    expect(block.isMatrix).toBe(true);
    const wrapper = mountBlock(block);
    const sections = wrapper.findAll('[data-testid="graph-variant"]');
    expect(sections).toHaveLength(2);
    expect(sections[0].text()).toContain('GO=1.21');
    expect(sections[1].text()).toContain('GO=1.22');
  });

  it('forwards select and hover from cards', async () => {
    const wrapper = mountBlock(failedBlock());
    const card = wrapper.find('button[data-state="failed"]');
    await card.trigger('click');
    expect(wrapper.emitted('select')?.[0]).toEqual([15]);
    await card.trigger('mouseenter');
    await card.trigger('mouseleave');
    expect(wrapper.emitted('hover')).toEqual([[15], [null]]);
  });
});

describe('pipelineGraphStepCard', () => {
  it('sets full title and truncates the name', () => {
    const name = 'a'.repeat(60);
    const wrapper = cardFor('success', name, { started: undefined, finished: undefined });
    expect(wrapper.attributes('title')).toBe(name);
    expect(wrapper.find('[data-testid="graph-card-name"]').classes()).toContain('truncate');
  });

  it('repeats the second line in the title, since it can be cut off too', () => {
    const wrapper = cardFor('pending', 'deploy', { started: undefined });
    expect(wrapper.attributes('title')).toBe('deploy\nqueued');
  });

  it('applies emphasis classes by state', () => {
    expect(cardFor('failure').classes().join(' ')).toContain('--graph-failed');
    expect(cardFor('running').classes()).toContain('graph-pulse');
    expect(cardFor('blocked').classes().join(' ')).toContain('--graph-waiting');
    expect(cardFor('skipped').classes()).toContain('border-dashed');
  });

  it('keeps the selection ring on a selected running card', () => {
    const block = buildGraphBlocks([workflow(1, 'w', [step(1, 'x', 'running')])], 'running')[0];
    const wrapper = mount(PipelineGraphStepCard, {
      props: { cell: block.variants[0].cells[0], selected: true, dimmed: false, now: 200 },
      global: { plugins: [i18n] },
    });
    expect(wrapper.classes()).toContain('ring-2');
    expect(wrapper.classes()).toContain('graph-pulse');
  });

  it('uses only the dimmed opacity on a dimmed skipped card', () => {
    const block = buildGraphBlocks([workflow(1, 'w', [step(1, 'x', 'skipped')])], 'running')[0];
    const wrapper = mount(PipelineGraphStepCard, {
      props: { cell: block.variants[0].cells[0], selected: false, dimmed: true, now: 200 },
      global: { plugins: [i18n] },
    });
    expect(wrapper.classes()).toContain('opacity-20');
    expect(wrapper.classes()).not.toContain('opacity-60');
  });

  it('shows elapsed, duration and queued', () => {
    expect(cardFor('running').text()).toContain('1m 40s');
    expect(cardFor('success').text()).toContain('1m 5s');
    expect(cardFor('pending', 'x', { started: undefined }).text()).toContain('queued');
  });

  it('shows awaiting approval for a blocked step and nothing for a step that never started', () => {
    const notStarted = { started: undefined, finished: undefined };
    expect(cardFor('blocked', 'x', notStarted).text()).toContain('awaiting approval');
    expect(cardFor('blocked', 'x', notStarted).text()).not.toContain('queued');
    expect(cardFor('pending', 'x', notStarted).text()).toContain('queued');
    const killed = cardFor('killed', 'x', notStarted);
    expect(killed.text()).not.toContain('queued');
    expect(killed.text().trim()).toBe('x');
  });

  it('shows awaiting approval for a pending step whose workflow waits at a gate', () => {
    const notStarted = { started: undefined, finished: undefined };
    const card = cardFor('pending', 'migrate', notStarted, { state: 'blocked' });
    expect(card.text()).toContain('awaiting approval');
    expect(card.text()).not.toContain('queued');
  });

  it('shows a step that is allowed to fail as a warning without the failure tint', () => {
    const card = cardFor('failure', 'flaky', { failure: 'ignore' });
    expect(card.attributes('data-state')).toBe('warning');
    expect(card.classes().join(' ')).not.toContain('--graph-failed');
    expect(card.find('svg[role="img"]').attributes('aria-label')).toBe('allowed to fail');
  });

  it('shows approval controls next to the header of a workflow waiting at a gate', () => {
    const wrapper = mountBlock(gateBlock(), { approval });
    const controls = wrapper.findAll('[data-testid="graph-approval"]');
    expect(controls).toHaveLength(1);
    expect(wrapper.find('[data-testid="graph-block-header"] [data-testid="graph-approval"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="graph-block-heading"] [data-testid="graph-approval"]').exists()).toBe(true);
  });

  it('shows approval controls per variant of a matrix waiting at a gate', () => {
    const wrapper = mountBlock(gateBlock(true), { approval });
    expect(wrapper.findAll('[data-testid="graph-variant"] [data-testid="graph-approval"]')).toHaveLength(2);
  });

  it('shows no approval controls without approval context', () => {
    expect(mountBlock(gateBlock()).find('[data-testid="graph-approval"]').exists()).toBe(false);
  });

  it('emits select and hover', async () => {
    const wrapper = cardFor('success');
    await wrapper.trigger('click');
    await wrapper.trigger('focus');
    await wrapper.trigger('blur');
    expect(wrapper.emitted('select')).toEqual([[1]]);
    expect(wrapper.emitted('hover')).toEqual([[1], [null]]);
  });
});
