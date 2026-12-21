import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import type { SecretWithOrg } from '~/lib/api/types';

import SecretListGrouped from './SecretListGrouped.vue';

const getSecretAbbreviated = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getSecretAbbreviated }),
}));

vi.mock('~/compositions/useForges', () => ({
  useForges: () => ({ forges: ref([]), primaryForge: ref(undefined) }),
}));

const globalSecret: SecretWithOrg = {
  id: '1',
  repo_id: 0,
  org_id: 0,
  name: 'deploy_key',
  value: '',
  events: [],
  images: [],
  created_at: 0,
  updated_at: 0,
  org_name: '',
  scope_type: 'global',
};

function mountAs(permissions: string[], secret = globalSecret, context: 'admin' | 'repo' | 'user' = 'admin') {
  window.CROW_USER = { id: 5, login: 'u', admin: false, roles: [], permissions } as never;
  setActivePinia(createPinia());
  return mount(SecretListGrouped, {
    props: { secrets: [secret], isDeleting: false, searchTerm: '', context },
  });
}

// A row the user can edit and delete has the actions menu and no read-only badge.
function canManage(wrapper: ReturnType<typeof mountAs>) {
  return wrapper.find('[data-testid="row-actions"]').exists() && !wrapper.text().includes('readonly');
}

describe('secretListGrouped global secrets', () => {
  beforeEach(() => {
    window.CROW_USER = undefined;
  });

  it('lets a secrets manager edit and delete a global secret', async () => {
    const wrapper = mountAs(['secrets:write']);
    await flushPromises();
    expect(canManage(wrapper)).toBe(true);
  });

  it('keeps a global secret read-only for a plain user', async () => {
    const wrapper = mountAs([]);
    await flushPromises();
    expect(canManage(wrapper)).toBe(false);
  });
});

describe('secretListGrouped all-secrets view', () => {
  const repoSecret: SecretWithOrg = { ...globalSecret, repo_id: 7, repo_name: 'alice/app', scope_type: 'repo' };

  async function clickName(wrapper: ReturnType<typeof mountAs>) {
    const name = wrapper.findAll('button').find((button) => button.text() === repoSecret.name);
    await name!.trigger('click');
  }

  it('offers editing a secret the API marks as editable', async () => {
    const wrapper = mountAs([], { ...repoSecret, can_edit: true }, 'user');
    await flushPromises();

    expect(canManage(wrapper)).toBe(true);
    expect(wrapper.find('[title="secrets.show_value"]').exists()).toBe(true);
    await clickName(wrapper);
    expect(wrapper.emitted('edit')).toHaveLength(1);
  });

  it('hides editing and the value for a secret the API marks as read-only', async () => {
    const wrapper = mountAs([], { ...repoSecret, can_edit: false }, 'user');
    await flushPromises();

    expect(canManage(wrapper)).toBe(false);
    expect(wrapper.find('[title="secrets.show_value"]').exists()).toBe(false);
    await clickName(wrapper);
    expect(wrapper.emitted('edit')).toBeUndefined();
  });
});

describe('secretListGrouped value preview', () => {
  const repoSecret: SecretWithOrg = {
    ...globalSecret,
    repo_id: 7,
    repo_name: 'alice/app',
    scope_type: 'repo',
    events: ['push', 'tag'] as SecretWithOrg['events'],
  };

  async function reveal(value: string) {
    getSecretAbbreviated.mockReset().mockResolvedValue({ value });
    const wrapper = mountAs([], repoSecret, 'repo');
    await flushPromises();
    const toggle = wrapper.find('button[aria-pressed]');
    await toggle.trigger('click');
    await flushPromises();
    return wrapper;
  }

  it('shows the abbreviated value and marks the control pressed', async () => {
    const wrapper = await reveal('abcdef...uvwxyz');
    expect(wrapper.find('code').text()).toBe('abcdef...uvwxyz');
    expect(wrapper.find('button[aria-pressed]').attributes('aria-pressed')).toBe('true');
  });

  it('says so when the value is too short to preview', async () => {
    const wrapper = await reveal('***');
    expect(wrapper.find('code').exists()).toBe(false);
    expect(wrapper.text()).toContain('value_no_preview');
    expect(wrapper.find('button[aria-pressed]').attributes('aria-pressed')).toBe('true');
  });

  it('lists events without controls that change them', async () => {
    const wrapper = mountAs([], repoSecret, 'repo');
    await flushPromises();
    expect(wrapper.findAll('td span.h-5')).toHaveLength(2);
    expect(wrapper.find('td span.h-5 button').exists()).toBe(false);
  });
});
