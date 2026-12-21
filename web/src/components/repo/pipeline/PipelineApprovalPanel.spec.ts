import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import PipelineApprovalPanel from './PipelineApprovalPanel.vue';

const approvePipeline = vi.fn();
const approveAlwaysPipeline = vi.fn();
const declinePipeline = vi.fn();
const setPipeline = vi.fn();
const loadPipeline = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ approvePipeline, approveAlwaysPipeline, declinePipeline }),
}));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify: vi.fn() }) }));
vi.mock('~/store/pipelines', () => ({ usePipelineStore: () => ({ setPipeline, loadPipeline }) }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

function mountPanel(event = 'pull_request', pipeline: Record<string, unknown> = {}) {
  return mount(PipelineApprovalPanel, {
    global: {
      provide: {
        pipeline: ref({ number: 48, event, ...pipeline }),
        repo: ref({ id: 1 }),
        'repo-permissions': ref({ push: true }),
      },
      mocks: {
        $t: (key: string, named?: Record<string, unknown>) => (named ? `${key}:${JSON.stringify(named)}` : key),
      },
      stubs: {
        UserAvatar: true,
        RouterLink: { template: '<a><slot /></a>' },
        AlertDialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
        AlertDialogContent: { template: '<div><slot /></div>' },
        AlertDialogHeader: { template: '<div><slot /></div>' },
        AlertDialogTitle: { template: '<div><slot /></div>' },
        AlertDialogDescription: { template: '<div><slot /></div>' },
        AlertDialogFooter: { template: '<div><slot /></div>' },
        AlertDialogCancel: { template: '<button><slot /></button>' },
        AlertDialogAction: { props: ['action'], template: '<button @click="action?.()"><slot /></button>' },
      },
    },
  });
}

const button = (wrapper: ReturnType<typeof mountPanel>, id: string) => wrapper.find(`[data-testid="${id}"]`);

describe('pipelineApprovalPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('leads with who triggered the pipeline, its source branch and how many files it changes', () => {
    const summary = mountPanel('pull_request', {
      sender: 'j-chen',
      author: 'j-chen',
      branch: 'main',
      refspec: 'fix/flaky-limiter:main',
      changed_files: ['a', 'b'],
      from_fork: true,
    }).find('[data-testid="pipeline-approval-summary"]');

    expect(summary.text()).toContain('"author":"j-chen"');
    expect(summary.find('[data-testid="pipeline-approval-branch"]').text()).toBe('fix/flaky-limiter');
    expect(summary.find('[data-testid="pipeline-approval-files"]').text()).toContain('"count":2');
    expect(summary.text()).toContain('repo.pipeline.protected.from_fork');
  });

  it('falls back to the branch and the author, and leaves out a count it does not have', () => {
    const summary = mountPanel('push', { author: 'j-chen', branch: 'main' }).find(
      '[data-testid="pipeline-approval-summary"]',
    );

    expect(summary.text()).toContain('"author":"j-chen"');
    expect(summary.find('[data-testid="pipeline-approval-branch"]').text()).toBe('main');
    expect(summary.find('[data-testid="pipeline-approval-files"]').exists()).toBe(false);
  });

  it('keeps a slow approval to one request and blocks the other decisions', async () => {
    let finish!: (value: unknown) => void;
    approvePipeline.mockReturnValue(new Promise((resolve) => (finish = resolve)));
    const wrapper = mountPanel();

    await button(wrapper, 'pipeline-approve-once').trigger('click');
    await button(wrapper, 'pipeline-approve-once').trigger('click');
    await button(wrapper, 'pipeline-approve-always').trigger('click');

    expect(approvePipeline).toHaveBeenCalledTimes(1);
    expect(approveAlwaysPipeline).not.toHaveBeenCalled();
    expect(button(wrapper, 'pipeline-approve-once').attributes('aria-busy')).toBe('true');
    expect(button(wrapper, 'pipeline-decline').attributes('disabled')).toBeDefined();

    finish({ number: 48 });
    await flushPromises();
    expect(setPipeline).toHaveBeenCalledTimes(1);
    expect(button(wrapper, 'pipeline-approve-once').attributes('disabled')).toBeUndefined();
  });

  it('declines only after the confirmation', async () => {
    declinePipeline.mockResolvedValue(undefined);
    const wrapper = mountPanel();

    await button(wrapper, 'pipeline-decline').trigger('click');
    expect(declinePipeline).not.toHaveBeenCalled();

    await button(wrapper, 'pipeline-decline-confirm').trigger('click');
    await flushPromises();
    expect(declinePipeline).toHaveBeenCalledTimes(1);
    expect(loadPipeline).toHaveBeenCalledWith(1, 48);
  });

  it('names what always approve grants and how to revoke it before granting it', async () => {
    approveAlwaysPipeline.mockResolvedValue({ number: 48 });
    const wrapper = mountPanel('pull_request', { sender: 'j-chen', ref: 'refs/pull/12/head' });

    await button(wrapper, 'pipeline-approve-always').trigger('click');
    expect(approveAlwaysPipeline).not.toHaveBeenCalled();

    const dialog = button(wrapper, 'pipeline-approve-always-dialog').text();
    expect(dialog).toContain('repo.pipeline.protected.always_confirm_title_pr');
    expect(dialog).toContain('repo.pipeline.protected.always_confirm_grant_pr');
    expect(dialog).toContain('repo.pipeline.protected.always_confirm_revoke');

    await button(wrapper, 'pipeline-approve-always-confirm').trigger('click');
    await flushPromises();
    expect(approveAlwaysPipeline).toHaveBeenCalledWith(1, '48');
  });

  it('rejects a failed always approve, so the dialog stays open', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    approveAlwaysPipeline.mockRejectedValue(new Error('offline'));
    const wrapper = mountPanel();
    const { approveAlways } = wrapper.vm as unknown as { approveAlways: () => Promise<void> };

    await expect(approveAlways()).rejects.toThrow('offline');
  });

  it('explains the always-approve scope only where it applies', () => {
    expect(mountPanel().text()).toContain('repo.pipeline.protected.approve_always_scope');
    expect(mountPanel('push').text()).not.toContain('repo.pipeline.protected.approve_always_scope');
  });
});
