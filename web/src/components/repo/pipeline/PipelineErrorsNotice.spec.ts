import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import type { PipelineError } from '~/lib/api/types';

import PipelineErrorsNotice from './PipelineErrorsNotice.vue';

function mountNotice(errors: PipelineError[]) {
  return mount(PipelineErrorsNotice, {
    props: { errors },
    global: {
      mocks: { $t: (key: string, named?: { count: number }) => (named ? `${key}:${named.count}` : key) },
      stubs: { Icon: true, RouterLink: { props: ['to'], template: '<a data-link :data-to="to.name"><slot /></a>' } },
    },
  });
}

const error = (message: string) => ({ type: 'compiler', message, is_warning: false }) as PipelineError;

describe('pipelineErrorsNotice', () => {
  it('leads with the first error and links to all errors', () => {
    const wrapper = mountNotice([error('workflow "lint" has no steps'), error('second')]);

    expect(wrapper.attributes('role')).toBe('alert');
    expect(wrapper.text()).toContain('repo.pipeline.errors_notice_title:2');
    expect(wrapper.text()).toContain('workflow "lint" has no steps');
    expect(wrapper.text()).not.toContain('second');
    expect(wrapper.get('[data-link]').attributes('data-to')).toBe('repo-pipeline-errors');
  });
});
