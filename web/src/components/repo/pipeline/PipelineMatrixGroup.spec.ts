import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import type { PipelineStep, PipelineWorkflow } from '~/lib/api/types';

import PipelineMatrixGroup from './PipelineMatrixGroup.vue';

vi.mock('~/compositions/useApiClient', () => ({ default: () => ({}) }));

function variant(id: number, axis: string): PipelineWorkflow {
  const step = {
    id: id * 10,
    uuid: `step-${id}`,
    pipeline_id: 1,
    pid: id * 10,
    ppid: id,
    name: 'test',
    state: 'failure',
    exit_code: 1,
    attempt: 1,
    original_step_id: 0,
  } as unknown as PipelineStep;
  return {
    id,
    pipeline_id: 1,
    pid: id,
    name: `build/${axis}`,
    pipeline_name: 'build',
    state: 'failure',
    environ: { GO: axis },
    original_workflow_id: 0,
    attempt: 1,
    children: [step],
  } as unknown as PipelineWorkflow;
}

function mountGroup() {
  const workflows = [variant(1, '1.25'), variant(2, '1.26')];
  return mount(PipelineMatrixGroup, {
    props: {
      workflows,
      allWorkflows: workflows,
      groupName: 'build',
      agentDetails: {},
      isCancelingWorkflow: {},
      isRerunningWorkflow: {},
      isRerunningStep: {},
      treeView: false,
    },
    global: {
      mocks: { $t: (key: string) => key },
      provide: { 'repo-permissions': ref({ pull: true, push: true }) },
      stubs: {
        Icon: true,
        PipelineStatusIcon: true,
        PipelineStepDuration: true,
        PipelineStepSkipNote: true,
        PipelineCacheStepMarker: true,
        MatrixVariantChips: { template: '<div><button data-testid="more-axes" /></div>' },
      },
    },
  });
}

describe('pipelineMatrixGroup', () => {
  it('takes the steps of a closed variant out of the page, rerun included', async () => {
    const wrapper = mountGroup();
    const steps = () => wrapper.findAll<HTMLElement>('[data-testid="variant-steps"]');

    expect(steps().every((node) => node.element.style.display === 'none')).toBe(true);

    await wrapper.findAll('[data-testid="variant-toggle"]')[0].trigger('click');

    expect(steps()[0].element.style.display).not.toBe('none');
    expect(steps()[1].element.style.display).toBe('none');
  });

  it('takes the variants of a closed group out of the page', async () => {
    const wrapper = mountGroup();

    await wrapper.get('[aria-expanded="true"]').trigger('click');

    expect(wrapper.get<HTMLElement>('[data-testid="matrix-variants"]').element.style.display).toBe('none');
  });

  it('keeps the variant disclosure beside the row controls rather than around them', () => {
    const wrapper = mountGroup();

    for (const toggle of wrapper.findAll('[data-testid="variant-toggle"]')) {
      expect(toggle.element.tagName).toBe('BUTTON');
      expect(toggle.findAll('button, a')).toHaveLength(0);
    }
  });

  it('reveals a variant rerun with its row', () => {
    const wrapper = mountGroup();

    const rerun = wrapper.get('[aria-label="repo.pipeline.actions.rerun_workflow"]');
    expect(rerun.element.closest('.group\\/row')).not.toBeNull();
  });
});
