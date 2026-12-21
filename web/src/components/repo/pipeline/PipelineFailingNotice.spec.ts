import { flushPromises, mount } from '@vue/test-utils';
import type { VueWrapper } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { Pipeline, Repo } from '~/lib/api/types';

import PipelineFailingNotice from './PipelineFailingNotice.vue';

const getPipelineList = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({ default: () => ({ getPipelineList }) }));

const failed = { id: 9, number: 9, status: 'failure', event: 'cron', branch: 'main', message: 'daily' } as Pipeline;

let wrapper: VueWrapper<InstanceType<typeof PipelineFailingNotice>>;

function mountNotice(props: { filtered?: boolean; pipelines?: Pipeline[] } = {}) {
  return mount(PipelineFailingNotice, {
    props: {
      repo: { id: 1, default_branch: 'main' } as Repo,
      pipelines: props.pipelines ?? [failed],
      filtered: props.filtered ?? false,
    },
    global: {
      mocks: { $t: (key: string) => key },
      stubs: { Icon: true, PipelineStatusIcon: true, RouterLink: { template: '<a data-link><slot /></a>' } },
    },
  });
}

describe('pipelineFailingNotice', () => {
  beforeEach(() => {
    getPipelineList.mockReset().mockResolvedValue([]);
    localStorage.clear();
  });

  it('links to what is failing', () => {
    wrapper = mountNotice();
    expect(wrapper.find('[data-link]').exists()).toBe(true);
  });

  it('finds a failure that pull request runs pushed out of the loaded list', async () => {
    getPipelineList.mockImplementation(async (_: number, opts: { event: string }) =>
      Promise.resolve(opts.event === 'cron' ? [failed] : []),
    );
    wrapper = mountNotice({ pipelines: [] });
    await flushPromises();
    expect(wrapper.find('[data-link]').exists()).toBe(true);
  });

  it('asks only for default branch runs and keeps cron jobs in their own window', async () => {
    wrapper = mountNotice();
    await flushPromises();
    const asked = getPipelineList.mock.calls.map(([repoId, opts]) => ({ repoId, ...opts }));
    expect(asked).toEqual([
      expect.objectContaining({ repoId: 1, branch: 'main', event: 'push,manual' }),
      expect.objectContaining({ repoId: 1, branch: 'main', event: 'cron' }),
    ]);
  });

  it('does not fetch again when the same repository is refreshed', async () => {
    wrapper = mountNotice();
    await flushPromises();
    getPipelineList.mockClear();
    await wrapper.setProps({ repo: { id: 1, default_branch: 'main' } as Repo });
    await flushPromises();
    expect(getPipelineList).not.toHaveBeenCalled();
  });

  it('lets the live list overrule what was fetched earlier', async () => {
    getPipelineList.mockResolvedValue([failed]);
    wrapper = mountNotice({ pipelines: [] });
    await flushPromises();
    await wrapper.setProps({ pipelines: [{ ...failed, status: 'success' }] });
    expect(wrapper.find('[data-link]').exists()).toBe(false);
  });

  it('falls back to the live list when the history cannot be loaded', async () => {
    getPipelineList.mockRejectedValue(new Error('offline'));
    wrapper = mountNotice();
    await flushPromises();
    expect(wrapper.find('[data-link]').exists()).toBe(true);
  });

  it('ignores history that arrives after the repository changed', async () => {
    let finish = (_: Pipeline[]) => {};
    getPipelineList.mockImplementationOnce(async () => new Promise((resolve) => (finish = resolve)));
    wrapper = mountNotice({ pipelines: [] });
    await wrapper.setProps({ repo: { id: 2, default_branch: 'main' } as Repo });
    finish([failed]);
    await flushPromises();
    expect(wrapper.find('[data-link]').exists()).toBe(false);
  });

  it('stays silent about failures while a filter narrows the list', () => {
    wrapper = mountNotice({ filtered: true });
    expect(wrapper.find('[data-link]').exists()).toBe(false);
  });

  it('hides a dismissed failure, also after mounting again', async () => {
    wrapper = mountNotice();
    await wrapper.find('[data-dismiss]').trigger('click');
    expect(wrapper.find('[data-link]').exists()).toBe(false);
    wrapper.unmount();
    wrapper = mountNotice();
    expect(wrapper.find('[data-link]').exists()).toBe(false);
  });

  it('shows the notice again when another run fails', async () => {
    wrapper = mountNotice();
    await wrapper.find('[data-dismiss]').trigger('click');
    await wrapper.setProps({ pipelines: [{ ...failed, id: 10, number: 10 }] });
    expect(wrapper.find('[data-link]').exists()).toBe(true);
  });
});
