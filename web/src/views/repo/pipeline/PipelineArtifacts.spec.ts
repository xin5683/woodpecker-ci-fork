import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import type { RepoArtifacts } from '~/lib/api/types';

import PipelineArtifacts from './PipelineArtifacts.vue';

const getPipelineArtifacts = vi.fn();
const deleteRepoArtifact = vi.fn();
const permissions = ref({ admin: false });

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getPipelineArtifacts, deleteRepoArtifact }),
}));

vi.mock('~/compositions/useConfig', () => ({ default: () => ({ rootPath: '/ci' }) }));

vi.mock('~/compositions/useInjectProvide', () => ({
  requiredInject: (key: string) => {
    if (key === 'repo-permissions') return permissions;
    if (key === 'pipeline') return ref({ id: 8, number: 2, workflows: [{ id: 5, name: 'build' }] });
    return ref({ id: 3, full_name: 'owner/repo' });
  },
}));

vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify: vi.fn() }) }));
vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: () => {} }));

const populated: RepoArtifacts = {
  enabled: true,
  entries: [
    {
      id: 11,
      repo_id: 3,
      pipeline_id: 8,
      workflow_id: 5,
      name: 'dist',
      size: 2048,
      sha256: 'abc',
      committed: true,
      created: 1760000000,
      expires: 1770000000,
    },
  ],
};

async function render(result: RepoArtifacts) {
  getPipelineArtifacts.mockResolvedValue(result);
  const wrapper = mount(PipelineArtifacts, { global: { mocks: { $t: (key: string) => key } } });
  await flushPromises();
  return wrapper;
}

describe('pipeline artifacts', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    permissions.value = { admin: false };
  });

  it('lists the artifacts of the pipeline with a download link', async () => {
    const wrapper = await render(populated);
    expect(getPipelineArtifacts).toHaveBeenCalledWith(3, 8);
    expect(wrapper.find('[data-testid="artifact-entry"]').text()).toContain('dist');
    expect(wrapper.find('[data-testid="artifact-entry"]').text()).toContain('build');
    expect(wrapper.find('[data-testid="artifact-download"]').attributes('href')).toBe(
      '/ci/api/v1/repos/3/artifacts/11/download',
    );
  });

  it('offers deleting only to repository admins', async () => {
    expect((await render(populated)).find('[data-testid="artifact-delete"]').exists()).toBe(false);
    permissions.value = { admin: true };
    expect((await render(populated)).find('[data-testid="artifact-delete"]').exists()).toBe(true);
  });

  it('explains an empty pipeline', async () => {
    const wrapper = await render({ enabled: true, entries: [] });
    expect(wrapper.find('[data-testid="artifacts-empty"]').exists()).toBe(true);
  });
});
