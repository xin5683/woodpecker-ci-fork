import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Agent } from '~/lib/api/types';

import AgentDialog from './AgentDialog.vue';

const permissions = new Set<string>();

vi.mock('~/compositions/usePermissions', () => ({
  default: () => ({ can: (p: string) => permissions.has(p) }),
}));

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getOrgs: async () => [{ id: 5, name: 'acme' }] }),
}));

vi.mock('~/compositions/useDate', () => ({
  useDate: () => ({ timeAgo: () => 'Never' }),
}));

const agent = {
  id: 1,
  name: 'runner',
  org_ids: [5],
  no_schedule: false,
  priority: 0,
  token: '',
  last_contact: 0,
} as unknown as Agent;

function mountDialog() {
  return mount(AgentDialog, { props: { open: true, agent, scopeEditable: true }, attachTo: document.body });
}

describe('agentDialog organization scope', () => {
  beforeEach(() => {
    permissions.clear();
  });

  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('shows the organization scope with agents:register', async () => {
    permissions.add('agents:register');
    const wrapper = mountDialog();
    await flushPromises();

    expect(document.body.textContent).toContain('admin.settings.agents.scope.label');

    wrapper.unmount();
  });

  it('hides the organization scope without agents:register and saves the current organizations', async () => {
    permissions.add('agents:write');
    const wrapper = mountDialog();
    await flushPromises();

    expect(document.body.textContent).not.toContain('admin.settings.agents.scope.label');

    document.querySelector<HTMLButtonElement>('button[type="submit"]')?.click();
    await flushPromises();

    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({ id: 1, org_ids: [5] });

    wrapper.unmount();
  });
});

describe('agentDialog failed save', () => {
  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('keeps the reason on the form and clears it when the dialog closes', async () => {
    const wrapper = mountDialog();
    await flushPromises();

    await wrapper.setProps({ saveError: new Error('name taken') });
    await flushPromises();
    expect(document.querySelector('[data-testid="form-error"]')?.textContent).toContain('name taken');

    await wrapper.setProps({ open: false });
    await flushPromises();
    await wrapper.setProps({ open: true });
    await flushPromises();
    expect(document.querySelector('[data-testid="form-error"]')).toBeNull();

    wrapper.unmount();
  });

  it('stays open while a save runs, so that a failure has a place to show', async () => {
    const wrapper = mountDialog();
    await wrapper.setProps({ isSaving: true });
    await flushPromises();

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await flushPromises();

    expect(wrapper.emitted('update:open')).toBeUndefined();

    wrapper.unmount();
  });
});
