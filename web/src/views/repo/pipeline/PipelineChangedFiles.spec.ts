import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import { ApiRequestError } from '~/lib/api/client';

import PipelineChangedFiles from './PipelineChangedFiles.vue';

const getPipelineDiff = vi.fn();
const getLogs = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({ default: () => ({ getPipelineDiff, getLogs }) }));
vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: vi.fn() }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

const FORGE_URL = 'https://forge.example/owner/repo/commit/abc';

const NEW_FILE_DIFF = [
  'diff --git a/go.mod b/go.mod',
  'new file mode 100644',
  '--- /dev/null',
  '+++ b/go.mod',
  '@@ -0,0 +1 @@',
  '+module crow',
].join('\n');

async function mountFiles(files = ['go.mod'], pipeline: Record<string, unknown> = {}) {
  const wrapper = mount(PipelineChangedFiles, {
    global: {
      provide: {
        repo: ref({ id: 1, full_name: 'owner/repo' }),
        pipeline: ref({ number: 1, changed_files: files, forge_url: FORGE_URL, ...pipeline }),
      },
      mocks: { $t: (key: string) => key },
      stubs: { Icon: true, RouterLink: { template: '<a><slot /></a>' } },
    },
  });
  await flushPromises();
  return wrapper;
}

describe('pipeline changed files tab', () => {
  beforeEach(() => {
    getPipelineDiff.mockReset();
    getLogs.mockReset();
  });

  it('groups the files by folder and shows each by its name', async () => {
    getPipelineDiff.mockRejectedValue(new ApiRequestError('unavailable', 501));
    const wrapper = await mountFiles(['src/b.go', 'go.mod', 'src/a.go']);

    const folders = wrapper.findAll('[data-testid="changed-folder"]').map((folder) => folder.text());
    expect(folders).toEqual(['repo.pipeline.root_folder1', 'src2']);
    expect(wrapper.findAll('[data-testid="changed-file-plain"]').map((file) => file.text())).toEqual([
      'go.mod',
      'b.go',
      'a.go',
    ]);
  });

  it('marks the files the failing step mentions', async () => {
    getPipelineDiff.mockRejectedValue(new ApiRequestError('unavailable', 501));
    getLogs.mockResolvedValue([{ id: 1, step_id: 7, time: 0, line: 3, data: btoa('a_test.go:9: boom'), type: 0 }]);
    const wrapper = await mountFiles(['src/a_test.go', 'src/b.go'], {
      status: 'failure',
      workflows: [
        {
          id: 1,
          pid: 1,
          state: 'failure',
          children: [{ id: 7, pid: 2, name: 'unit', state: 'failure', exit_code: 1 }],
        },
      ],
    });

    expect(wrapper.findAll('[data-testid="file-in-failing-log"]')).toHaveLength(1);
    expect(wrapper.find('[data-testid="failing-log-summary"]').exists()).toBe(true);
  });

  it('lists the files all the same when the failing log cannot be read', async () => {
    getPipelineDiff.mockRejectedValue(new ApiRequestError('unavailable', 501));
    getLogs.mockRejectedValue(new ApiRequestError('boom', 502));
    const wrapper = await mountFiles(['src/a.go'], {
      status: 'failure',
      workflows: [{ id: 1, pid: 1, state: 'failure', children: [{ id: 7, pid: 2, name: 'unit', state: 'failure' }] }],
    });

    expect(wrapper.find('[data-testid="file-in-failing-log"]').exists()).toBe(false);
    expect(wrapper.text()).toContain('a.go');
  });

  it('labels a file with how it changed', async () => {
    getPipelineDiff.mockResolvedValue({ diff: NEW_FILE_DIFF });
    const wrapper = await mountFiles();
    expect(wrapper.find('[data-testid="file-status"]').text()).toBe('repo.pipeline.file_status.added');
  });

  it('keeps the file names and offers a retry when the diff request fails', async () => {
    getPipelineDiff.mockRejectedValueOnce(new ApiRequestError('boom', 502)).mockResolvedValue({ diff: NEW_FILE_DIFF });
    const wrapper = await mountFiles();

    expect(wrapper.text()).toContain('go.mod');
    await wrapper.find('[data-testid="error-state"] button').trigger('click');
    await flushPromises();

    expect(getPipelineDiff).toHaveBeenCalledTimes(2);
    expect(wrapper.find('[data-testid="error-state"]').exists()).toBe(false);
  });

  it.each([401, 501])('does not offer a pointless retry for a %i', async (status) => {
    getPipelineDiff.mockRejectedValue(new ApiRequestError('unavailable', status));
    const wrapper = await mountFiles();

    expect(wrapper.find('[data-testid="error-state"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="diff-not-available"]').exists()).toBe(true);
  });

  it('offers no expander without a diff and links the path to the forge instead', async () => {
    getPipelineDiff.mockRejectedValue(new ApiRequestError('unavailable', 501));
    const wrapper = await mountFiles();

    expect(wrapper.find('details').exists()).toBe(false);
    expect(wrapper.find('[data-testid="changed-file-plain"]').attributes('href')).toBe(FORGE_URL);
  });

  it('keeps the expander of a file that has a diff', async () => {
    getPipelineDiff.mockResolvedValue({ diff: NEW_FILE_DIFF });
    const wrapper = await mountFiles();

    expect(wrapper.find('details').exists()).toBe(true);
    expect(wrapper.find('[data-testid="changed-file-plain"]').exists()).toBe(false);
  });

  it('says so when the forge reported no changed files', async () => {
    getPipelineDiff.mockResolvedValue({ diff: '' });
    const wrapper = await mountFiles([]);
    expect(wrapper.find('[data-testid="empty-state"]').exists()).toBe(true);
  });
});
