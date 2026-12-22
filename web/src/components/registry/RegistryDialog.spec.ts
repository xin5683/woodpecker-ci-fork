import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { computed, ref } from 'vue';

import RegistryDialog from './RegistryDialog.vue';

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getUserOrgs: vi.fn().mockResolvedValue([]) }),
}));

vi.mock('~/compositions/usePermissions', () => ({
  default: () => ({ can: () => true }),
}));

vi.mock('~/compositions/useForges', () => ({
  useForges: () => ({ forges: computed(() => []), getForgeById: () => undefined }),
}));

vi.mock('~/compositions/useTheme', () => ({
  useTheme: () => ({ theme: ref('light') }),
}));

async function openDialog(props: Record<string, unknown> = {}) {
  const wrapper = mount(RegistryDialog, {
    props: { open: false, hideTrigger: true, ...props },
    attachTo: document.body,
  });
  await wrapper.setProps({ open: true });
  await flushPromises();
  return wrapper;
}

describe('registry dialog', () => {
  it('focuses the first invalid field on an empty submit', async () => {
    const wrapper = await openDialog();

    document.querySelector<HTMLFormElement>('#registryForm')!.requestSubmit();
    await flushPromises();

    expect(document.activeElement?.id).toBe('registry-address');
    expect(wrapper.emitted('save')).toBeUndefined();

    wrapper.unmount();
  });

  it('locks the address and hides the scope while editing', async () => {
    const wrapper = await openDialog({ registry: { id: 1, address: 'docker.io', username: 'crow' } });

    expect(document.querySelector<HTMLInputElement>('#registry-address')?.disabled).toBe(true);
    expect(document.querySelector('#scope-global')).toBeNull();

    wrapper.unmount();
  });

  it('shows the fields of the provider type of a registry', async () => {
    const wrapper = await openDialog({
      registry: {
        id: 2,
        address: '123456789012.dkr.ecr.eu-central-1.amazonaws.com',
        type: 'aws_ecr',
        provider_config: { access_key_id: 'AKIAEXAMPLE' },
      },
    });

    expect(document.querySelector('#registry-username')).toBeNull();
    expect(document.querySelector<HTMLInputElement>('#registry-access-key-id')?.value).toBe('AKIAEXAMPLE');
    expect(document.querySelector('#registry-region')).not.toBeNull();
    expect(document.querySelector<HTMLButtonElement>('#registry-type')?.disabled).toBe(true);

    wrapper.unmount();
  });

  it('fills in the Scaleway username for a Scaleway address', async () => {
    const wrapper = await openDialog();

    const address = document.querySelector<HTMLInputElement>('#registry-address')!;
    address.value = 'rg.fr-par.scw.cloud';
    address.dispatchEvent(new Event('input'));
    await flushPromises();

    expect(document.querySelector<HTMLInputElement>('#registry-username')?.value).toBe('nologin');

    wrapper.unmount();
  });

  it('shows a loading state on the submit button while saving', async () => {
    const wrapper = await openDialog({ isSaving: true });

    const submit = document.querySelector<HTMLButtonElement>('#registryForm button[type="submit"]');
    expect(submit?.disabled).toBe(true);
    expect(submit?.querySelector('.animate-spin, svg')).not.toBeNull();

    wrapper.unmount();
  });
});
