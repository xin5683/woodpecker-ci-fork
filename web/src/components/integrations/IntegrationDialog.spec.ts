import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';
import IntegrationDialog from './IntegrationDialog.vue';

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({
    getUsers: vi.fn().mockResolvedValue([]),
    getUserOrgs: vi.fn().mockResolvedValue([]),
    getActiveRepos: vi.fn().mockResolvedValue([]),
  }),
}));

vi.mock('~/compositions/useTheme', () => ({
  useTheme: () => ({
    theme: ref('light'),
  }),
}));

describe('integration dialog', () => {
  it('shows save errors without clearing entered values', async () => {
    const wrapper = mount(IntegrationDialog, {
      props: {
        open: true,
        isSaving: false,
        integration: {
          name: 'Production secrets',
          type: 'vault',
        },
      },
      attachTo: document.body,
    });

    await flushPromises();
    await wrapper.setProps({ saveError: 'Vault authentication failed' });

    expect(document.querySelector('[role="alert"]')?.textContent).toContain('Vault authentication failed');
    expect(document.querySelector<HTMLInputElement>('#name')?.value).toBe('Production secrets');
    expect(wrapper.props('open')).toBe(true);

    wrapper.unmount();
  });

  it('leaves empty optional sections closed and summarizes them', async () => {
    const wrapper = mount(IntegrationDialog, {
      props: { open: true, isSaving: false },
      attachTo: document.body,
    });
    await flushPromises();

    const triggers = [...document.querySelectorAll('[data-slot="collapsible-trigger"]')];
    expect(triggers.map((trigger) => trigger.getAttribute('aria-expanded'))).toEqual(['false', 'false', 'false']);
    expect(triggers[1].textContent).toContain('integrations.no_allowlist');

    wrapper.unmount();
  });

  it('opens the optional sections that hold values', async () => {
    const wrapper = mount(IntegrationDialog, {
      props: {
        open: true,
        isSaving: false,
        integration: {
          id: 1,
          type: 'vault',
          config: JSON.stringify({ address: 'https://vault', role_id: 'role', namespace: 'admin' }),
          allowed_org_ids: [1],
          images: ['codefloe.com/crowci/buildx'],
        },
      },
      attachTo: document.body,
    });
    await flushPromises();

    const triggers = [...document.querySelectorAll('[data-slot="collapsible-trigger"]')];
    expect(triggers.map((trigger) => trigger.getAttribute('aria-expanded'))).toEqual(['true', 'true', 'true']);

    wrapper.unmount();
  });

  it('never hides a required field in a closed section', async () => {
    const wrapper = mount(IntegrationDialog, {
      props: { open: true, isSaving: false },
      attachTo: document.body,
    });
    await flushPromises();

    expect(document.querySelectorAll('[data-slot="collapsible-content"] [required]')).toHaveLength(0);

    wrapper.unmount();
  });
});
