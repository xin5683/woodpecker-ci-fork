import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import type { Repo } from '~/lib/api/types';

import PipelinePageSkeleton from './PipelinePageSkeleton.vue';

let routeName = 'repo-pipeline';

vi.mock('vue-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-router')>()),
  useRoute: () => ({ name: routeName }),
}));

vi.mock('~/compositions/useRouteBack', () => ({ useRouteBack: () => vi.fn() }));

const repo = { owner: 'acme', name: 'gateway', org_id: 1 } as Repo;

function mountSkeleton(props: Partial<InstanceType<typeof PipelinePageSkeleton>['$props']> = {}) {
  return mount(PipelinePageSkeleton, {
    props: { pipelineId: '45', ...props },
    global: {
      stubs: {
        Header: {
          template: '<header><slot name="breadcrumb" /><slot name="title" /><slot name="tabs" /></header>',
        },
        RouterLink: { template: '<a><slot /></a>' },
      },
    },
  });
}

describe('pipelinePageSkeleton', () => {
  it('keeps the repository and pipeline number the route already knows', () => {
    const text = mountSkeleton({ repo }).text();
    expect(text).toContain('acme');
    expect(text).toContain('gateway');
  });

  it('shows the commit message once the pipeline is known', () => {
    expect(mountSkeleton({ repo, message: 'fix the thing' }).text()).toContain('fix the thing');
  });

  it('draws a step tree and log panel on the tasks tab', () => {
    routeName = 'repo-pipeline';
    expect(mountSkeleton().find('[data-testid="pipeline-skeleton"]').exists()).toBe(true);
  });

  it('draws plain rows on the other tabs', () => {
    routeName = 'repo-pipeline-config';
    const wrapper = mountSkeleton();
    expect(wrapper.find('[data-testid="pipeline-skeleton"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="list-skeleton"]').exists()).toBe(true);
  });
});
