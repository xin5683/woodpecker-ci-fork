import type { PipelineStatus, PipelineWorkflow } from '~/lib/api/types';
import { DOMWrapper, mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import { ref } from 'vue';
import { createI18n } from 'vue-i18n';
import PipelineMatrixGroup from './PipelineMatrixGroup.vue';
import PipelineMatrixGroupMobile from './PipelineMatrixGroupMobile.vue';
import en from '~/assets/locales/en.json';

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

function entry(id: number, axisId: number, state: PipelineStatus): PipelineWorkflow {
  return {
    id,
    pipeline_id: 1,
    pid: id,
    name: 'build-image',
    pipeline_name: 'build-image',
    state,
    axis_id: axisId,
    environ: { VERSION: '1.0', OS: 'linux' },
    original_workflow_id: 0,
    attempt: 1,
    children: [],
  };
}

const workflows = [entry(1, 1, 'success'), entry(2, 2, 'failure')];
const global = { plugins: [i18n], provide: { 'repo-permissions': ref({ push: true }) } };

function chipTexts(element: Element): string[] {
  return new DOMWrapper(element).findAll('[data-chip]').map((chip) => chip.text());
}

describe('matrix groups with identical entries', () => {
  it('labels each desktop row, failed entries first', () => {
    const wrapper = mount(PipelineMatrixGroup, {
      global,
      props: {
        workflows,
        allWorkflows: workflows,
        groupName: 'build-image',
        agentDetails: {},
        isCancelingWorkflow: {},
        isRerunningWorkflow: {},
        isRerunningStep: {},
        treeView: false,
      },
    });
    expect(chipTexts(wrapper.element as Element)).toEqual(['entry=2', 'entry=1']);
  });

  it('labels each mobile row', () => {
    const wrapper = mount(PipelineMatrixGroupMobile, {
      global,
      props: { workflows, allWorkflows: workflows, groupName: 'build-image' },
    });
    expect(chipTexts(wrapper.element as Element)).toEqual(['entry=1', 'entry=2']);
  });
});
