import type { PipelineWorkflow } from '~/lib/api/types';
import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import PipelineGraphApprovalControls from '../PipelineGraphApprovalControls.vue';
import en from '~/assets/locales/en.json';
import { announce } from '~/lib/announce';

vi.mock('~/lib/announce', () => ({ announce: vi.fn() }));
const workflowApprove = vi.fn();
const workflowDecline = vi.fn();
const notify = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ workflowApprove, workflowDecline }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify }),
}));

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

// 2026-01-01T00:00:00Z in unix seconds.
const NOW = 1767225600;

function gate(extra: Partial<PipelineWorkflow> = {}): PipelineWorkflow {
  return {
    id: 7,
    pipeline_id: 1,
    pid: 4,
    name: 'deploy',
    pipeline_name: 'deploy',
    state: 'blocked',
    original_workflow_id: 0,
    attempt: 1,
    children: [],
    requires_approval: true,
    approval_state: 'pending',
    approval_users: ['pat-s'],
    approval_teams: ['devxy/admins'],
    approval_deadline: NOW + 2 * 3600,
    ...extra,
  };
}

function mountControls(canApprove = true, workflow = gate()) {
  return mount(PipelineGraphApprovalControls, {
    props: { repoId: 87, pipelineNumber: 3, workflow, canApprove, now: NOW },
    global: {
      plugins: [i18n],
      stubs: {
        // Render the confirmation inline so its buttons can be clicked.
        AlertDialog: { template: '<div><slot /></div>' },
        AlertDialogContent: { template: '<div data-testid="decline-dialog"><slot /></div>' },
        AlertDialogHeader: { template: '<div><slot /></div>' },
        AlertDialogTitle: { template: '<div><slot /></div>' },
        AlertDialogDescription: { template: '<div><slot /></div>' },
        AlertDialogFooter: { template: '<div><slot /></div>' },
        AlertDialogCancel: { template: '<button v-bind="$attrs"><slot /></button>' },
        AlertDialogAction: {
          props: ['action'],
          template: '<button v-bind="$attrs" @click="action?.()"><slot /></button>',
        },
      },
    },
  });
}

describe('pipelineGraphApprovalControls', () => {
  beforeEach(() => {
    workflowApprove.mockReset();
    workflowDecline.mockReset();
    notify.mockReset();
  });

  it('shows the approvers and the time left before the gate times out', () => {
    const text = mountControls().text();
    expect(text).toContain('pat-s, @devxy/admins');
    expect(text).toContain('Expires in');
  });

  it('approves the gate and reports it', async () => {
    let finish!: (value: PipelineWorkflow) => void;
    workflowApprove.mockReturnValueOnce(
      new Promise<PipelineWorkflow>((resolve) => {
        finish = resolve;
      }),
    );
    const wrapper = mountControls();
    await wrapper.get('[data-testid="graph-approve"]').trigger('click');
    expect(wrapper.get('[data-testid="graph-approve"]').attributes('disabled')).toBeDefined();
    finish(gate({ approval_state: 'approved' }));
    await flushPromises();
    expect(workflowApprove).toHaveBeenCalledWith(87, 3, 7);
    expect(wrapper.emitted('updated')).toHaveLength(1);
    expect(announce).toHaveBeenCalledWith('Workflow approved');
  });

  it('declines only after the confirmation', async () => {
    workflowDecline.mockResolvedValueOnce(gate({ approval_state: 'declined' }));
    const wrapper = mountControls();
    await wrapper.get('[data-testid="graph-decline"]').trigger('click');
    expect(workflowDecline).not.toHaveBeenCalled();
    expect(wrapper.get('[data-testid="decline-dialog"]').text()).toContain('deploy');
    await wrapper.get('[data-testid="graph-decline-confirm"]').trigger('click');
    await flushPromises();
    expect(workflowDecline).toHaveBeenCalledWith(87, 3, 7);
    expect(wrapper.emitted('updated')).toHaveLength(1);
  });

  it('reports a failed approval without emitting an update', async () => {
    workflowApprove.mockRejectedValueOnce(new Error('forbidden'));
    const wrapper = mountControls();
    await wrapper.get('[data-testid="graph-approve"]').trigger('click');
    await flushPromises();
    expect(wrapper.emitted('updated')).toBeUndefined();
    expect(notify).toHaveBeenCalledWith(expect.objectContaining({ type: 'error', text: 'forbidden' }));
    expect(wrapper.get('[data-testid="graph-approve"]').attributes('disabled')).toBeUndefined();
  });

  it('disables both buttons with a hint for users who may not approve', async () => {
    const wrapper = mountControls(false);
    expect(wrapper.get('[data-testid="graph-approve"]').attributes('disabled')).toBeDefined();
    expect(wrapper.get('[data-testid="graph-decline"]').attributes('disabled')).toBeDefined();
    expect(wrapper.get('[data-testid="graph-approval"]').attributes('title')).toContain('not authorized');
  });
});
