import { mount } from '@vue/test-utils';
import type { PipelineStep, PipelineWorkflow } from '~/lib/api/types';
import { describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import PipelineStepSkipNote from './PipelineStepSkipNote.vue';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string, named?: { step: string }) => (named ? `${key}:${named.step}` : key) }),
}));

const failed = { pid: 1, name: 'unit', state: 'failure' } as PipelineStep;
const skipped = { pid: 2, name: 'deploy', state: 'skipped', depends_on: ['unit'] } as PipelineStep;
const workflow = { state: 'failure', children: [failed, skipped] } as PipelineWorkflow;

function mountNote(step: PipelineStep, pipelineStatus = 'failure') {
  return mount(PipelineStepSkipNote, {
    props: { step, workflow },
    global: {
      mocks: { $t: (key: string) => key },
      provide: { pipeline: ref({ status: pipelineStatus }) },
    },
  });
}

describe('pipelineStepSkipNote', () => {
  it('says the step was skipped and why', () => {
    const note = mountNote(skipped).find('[data-testid="step-skipped"]');

    expect(note.text()).toBe('repo.pipeline.status.skipped');
    expect(note.attributes('title')).toBe('repo.pipeline.skip_reason.dependency_failed:unit');
  });

  it('renders nothing for a step that ran', () => {
    expect(mountNote(failed).find('[data-testid="step-skipped"]').exists()).toBe(false);
  });
});
