import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import type { Agent } from '~/lib/api/types';

import AgentRestartAction from './AgentRestartAction.vue';

import { announce } from '~/lib/announce';
vi.mock('~/lib/announce', () => ({ announce: vi.fn() }));

const requestAgentRestart = vi.fn();
const cancelAgentRestart = vi.fn();
const notify = vi.fn();

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ requestAgentRestart, cancelAgentRestart }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify }),
}));

const baseAgent = {
  id: 7,
  remote_update: 'restart',
  restart_requested: false,
  restart_queued: false,
} as Agent;

function mountAction(agent: Partial<Agent> = {}) {
  return mount(AgentRestartAction, {
    props: { agent: { ...baseAgent, ...agent } },
    global: {
      stubs: {
        // Render the dialog inline so the confirm button can be clicked.
        AlertDialog: { template: '<div><slot /></div>' },
        AlertDialogContent: { template: '<div><slot /></div>' },
        AlertDialogHeader: { template: '<div><slot /></div>' },
        AlertDialogTitle: { template: '<div><slot /></div>' },
        AlertDialogDescription: { template: '<div><slot /></div>' },
        AlertDialogFooter: { template: '<div><slot /></div>' },
        AlertDialogCancel: { template: '<button><slot /></button>' },
        AlertDialogAction: { props: ['action'], template: '<button v-bind="$attrs" @click="action"><slot /></button>' },
      },
    },
  });
}

describe('agentRestartAction', () => {
  it('offers no restart actions for permanently retired agents', () => {
    const wrapper = mountAction({ retired: true, restart_requested: true });
    expect(wrapper.find('[data-testid="agent-restart-request"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="agent-restart-cancel"]').exists()).toBe(false);
  });
  it('disables the request for agents that ignore restart requests', () => {
    const wrapper = mountAction({ remote_update: '' });
    const button = wrapper.get('[data-testid="agent-restart-request"]');
    expect(button.attributes('disabled')).toBeDefined();
    expect(wrapper.get('span[title]').attributes('title')).toBe('admin.settings.agents.restart.not_accepted');
  });

  it('explains an explicit opt-out', () => {
    const wrapper = mountAction({ remote_update: 'off' });
    expect(wrapper.get('[data-testid="agent-restart-request"]').attributes('disabled')).toBeDefined();
    expect(wrapper.get('span[title]').attributes('title')).toBe('admin.settings.agents.restart.opted_out');
  });

  it('follows the server default for agents that leave the mode unset', () => {
    const wrapper = mountAction({ remote_update: 'default' });
    expect(wrapper.get('[data-testid="agent-restart-request"]').attributes('disabled')).toBeDefined();
    expect(wrapper.get('span[title]').attributes('title')).toBe('admin.settings.agents.restart.server_default_off');

    window.CROW_AGENT_AUTO_RESTART = { policy: 'off', max_parallel: 1, restart_by_default: true };
    try {
      const allowed = mountAction({ remote_update: 'default' });
      expect(allowed.get('[data-testid="agent-restart-request"]').attributes('disabled')).toBeUndefined();
    } finally {
      window.CROW_AGENT_AUTO_RESTART = undefined;
    }
  });

  it('requests a restart after confirmation and emits the updated agent', async () => {
    requestAgentRestart.mockResolvedValueOnce({ ...baseAgent, restart_requested: true });
    const wrapper = mountAction();

    await wrapper.get('[data-testid="agent-restart-request"]').trigger('click');
    await wrapper.get('[data-testid="agent-restart-confirm"]').trigger('click');
    await flushPromises();

    expect(requestAgentRestart).toHaveBeenCalledWith(7);
    expect(wrapper.emitted('updated')?.[0]?.[0]).toMatchObject({ restart_requested: true });
    expect(announce).toHaveBeenCalledWith('admin.settings.agents.restart.requested');
  });

  it('offers to cancel a pending request', async () => {
    cancelAgentRestart.mockResolvedValueOnce({ ...baseAgent, restart_requested: false });
    const wrapper = mountAction({ restart_requested: true });

    expect(wrapper.find('[data-testid="agent-restart-request"]').exists()).toBe(false);
    await wrapper.get('[data-testid="agent-restart-cancel"]').trigger('click');
    await flushPromises();

    expect(cancelAgentRestart).toHaveBeenCalledWith(7);
    expect(wrapper.emitted('updated')?.[0]?.[0]).toMatchObject({ restart_requested: false });
  });

  it('offers to cancel a queued restart', () => {
    const wrapper = mountAction({ restart_queued: true });
    expect(wrapper.find('[data-testid="agent-restart-request"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="agent-restart-cancel"]').exists()).toBe(true);
  });
});
