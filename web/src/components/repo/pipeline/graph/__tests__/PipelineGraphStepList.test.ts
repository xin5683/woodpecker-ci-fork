import { mount } from '@vue/test-utils';
import type { PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import { buildGraphBlocks } from '~/lib/pipeline-graph-model';
import { describe, expect, it } from 'vitest';
import { createI18n } from 'vue-i18n';
import PipelineGraphBlock from '../PipelineGraphBlock.vue';
import PipelineGraphStepCard from '../PipelineGraphStepCard.vue';
import PipelineGraphStepList from '../PipelineGraphStepList.vue';
import en from '~/assets/locales/en.json';

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

function step(pid: number, name: string, state: PipelineStep['state'], dependsOn: string[] = []): PipelineStep {
  const ran = state !== 'skipped';
  return {
    id: pid,
    pid,
    name,
    state,
    depends_on: dependsOn,
    started: ran ? 1000 : undefined,
    finished: ran ? 1065 : undefined,
  } as PipelineStep;
}

const workflow = {
  id: 1,
  pid: 1,
  name: 'test',
  pipeline_name: 'test',
  state: 'failure',
  attempt: 1,
  original_workflow_id: 0,
  children: [
    // Declared out of order: the list follows the dependencies, not the declaration.
    step(4, 'integration', 'skipped', ['unit']),
    step(3, 'publish', 'skipped', ['unit']),
    step(2, 'unit', 'failure', ['clone']),
    step(1, 'clone', 'success'),
  ],
} as PipelineWorkflow;

const block = buildGraphBlocks([workflow], 'failure')[0];

function mountBlock(layout: 'graph' | 'list') {
  return mount(PipelineGraphBlock, {
    props: {
      block,
      layout,
      collapsed: false,
      selectedStepId: null,
      dimmed: () => false,
      highlightedEdges: new Set<string>(),
      now: 2000,
    },
    global: { plugins: [i18n] },
  });
}

describe('pipeline graph step list', () => {
  function mountList(dimmed: (pid: number) => boolean = () => false) {
    return mount(PipelineGraphStepList, {
      props: { variant: block.variants[0], selectedStepId: 2, dimmed, now: 2000 },
      global: { plugins: [i18n] },
    });
  }

  const pids = (wrapper: ReturnType<typeof mountList>) =>
    wrapper.findAll('[data-pid]').map((row) => row.attributes('data-pid'));

  it('lists the steps after what they depend on', () => {
    expect(pids(mountList()).slice(0, 2)).toEqual(['1', '2']);
  });

  it('spells out what a step needs and why it did not run', () => {
    const row = mountList().find('[data-pid="4"]');
    expect(row.find('[data-testid="graph-step-needs"]').text()).toBe('needs unit');
    expect(row.find('[data-testid="graph-skip-reason"]').text()).toBe('Skipped because unit failed');
  });

  it('marks the selected step and fades the ones a filter leaves out', () => {
    const wrapper = mountList((pid) => pid === 1);
    expect(wrapper.find('[data-pid="2"]').classes()).toContain('ring-2');
    expect(wrapper.find('[data-pid="1"]').classes()).toContain('opacity-20');
  });

  it('reports the picked step', async () => {
    const wrapper = mountList();
    await wrapper.find('[data-pid="2"]').trigger('click');
    expect(wrapper.emitted('select')).toEqual([[2]]);
  });
});

describe('pipeline graph skip reasons', () => {
  it('states each reason once beneath the graph, as a sentence naming its steps', () => {
    const notes = mountBlock('graph').findAll('[data-testid="graph-skip-reasons"] li');
    expect(notes).toHaveLength(1);
    expect(notes[0].text()).toBe('integration, publish skipped because unit failed');
  });

  it.each([
    ['failure', 'clone, compile skipped because lint failed'],
    ['skipped', 'clone, compile skipped because lint was skipped'],
  ] as const)('blames the workflow a skipped workflow needed when it ended as %s', (needed, sentence) => {
    const lint = { ...workflow, id: 1, pid: 1, name: 'lint', pipeline_name: 'lint', state: needed, children: [] };
    const build = {
      ...workflow,
      id: 2,
      pid: 2,
      name: 'build',
      pipeline_name: 'build',
      state: 'skipped',
      depends_on: ['lint'],
      children: [step(5, 'clone', 'skipped'), step(6, 'compile', 'skipped')],
    } as PipelineWorkflow;
    const blocks = buildGraphBlocks([lint, build], 'failure');
    const wrapper = mount(PipelineGraphBlock, {
      props: {
        block: blocks.find((candidate) => candidate.name === 'build')!,
        layout: 'graph',
        collapsed: false,
        selectedStepId: null,
        dimmed: () => false,
        highlightedEdges: new Set<string>(),
        now: 2000,
      },
      global: { plugins: [i18n] },
    });
    expect(wrapper.find('[data-testid="graph-skip-reasons"] li').text()).toBe(sentence);
  });

  it('says the workflow was skipped when nothing it needed explains why', () => {
    const skipped = { ...workflow, state: 'skipped', children: [step(5, 'clone', 'skipped')] } as PipelineWorkflow;
    const wrapper = mount(PipelineGraphBlock, {
      props: {
        block: buildGraphBlocks([skipped], 'failure')[0],
        layout: 'graph',
        collapsed: false,
        selectedStepId: null,
        dimmed: () => false,
        highlightedEdges: new Set<string>(),
        now: 2000,
      },
      global: { plugins: [i18n] },
    });
    expect(wrapper.find('[data-testid="graph-skip-reasons"] li').text()).toBe(
      'clone skipped because the workflow was skipped',
    );
  });

  it('keeps a card to its status and the tooltip to the reason', () => {
    const cell = block.variants[0].cells.find((candidate) => candidate.step.name === 'publish')!;
    const card = mount(PipelineGraphStepCard, {
      props: { cell, selected: false, dimmed: false, now: 2000 },
      global: { plugins: [i18n] },
    });
    expect(card.text()).toContain('Skipped');
    expect(card.text()).not.toContain('unit failed');
    expect(card.attributes('title')).toBe('publish\nSkipped because unit failed');
  });

  it('swaps the graph for the list, which carries the reasons itself', () => {
    const wrapper = mountBlock('list');
    expect(wrapper.find('[data-graph-scroll]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="graph-step-list"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="graph-skip-reasons"]').exists()).toBe(false);
  });
});
