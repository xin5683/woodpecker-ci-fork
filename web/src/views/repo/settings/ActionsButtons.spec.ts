import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { computed, nextTick } from 'vue';

import type { Repo } from '~/lib/api/types';
import { useRepoStore } from '~/store/repos';

import ActionsButtons from './ActionsButtons.vue';

const activateRepo = vi.fn();
const deleteRepo = vi.fn();
const rotateRepoWebhookSecret = vi.fn();
const replace = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ activateRepo, deleteRepo, rotateRepoWebhookSecret }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify: vi.fn() }),
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({ replace }),
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

const disabledRepo = {
  id: 5,
  forge_id: 2,
  forge_remote_id: 'remote-5',
  active: false,
  full_name: 'acme/gateway',
} as Repo;

function mountButtons() {
  const store = useRepoStore();
  store.setRepo(disabledRepo);
  return mount(ActionsButtons, {
    global: {
      mocks: { $t: (key: string, named?: Record<string, unknown>) => `${key} ${JSON.stringify(named ?? {})}` },
      provide: { repo: computed(() => store.repos.get(disabledRepo.id)) },
      stubs: {
        Teleport: true,
        'i18n-t': { template: '<span><slot name="name" /></span>' },
        AlertDialog: { props: ['open'], template: '<div><slot /></div>' },
        AlertDialogTrigger: { template: '<div @click="$emit(\'open\')"><slot /></div>' },
        AlertDialogContent: { template: '<div><slot /></div>' },
        AlertDialogHeader: { template: '<div><slot /></div>' },
        AlertDialogTitle: { template: '<div><slot /></div>' },
        AlertDialogDescription: { template: '<div><slot /></div>' },
        AlertDialogFooter: { template: '<div><slot /></div>' },
        AlertDialogCancel: { template: '<button><slot /></button>' },
        AlertDialogAction: {
          props: ['action', 'disabled'],
          template: '<button :disabled="disabled" @click="action?.()"><slot /></button>',
        },
      },
    },
  });
}

function button(wrapper: ReturnType<typeof mountButtons>, label: string) {
  return wrapper.findAll('button').find((b) => b.text() === `${label} {}`);
}

describe('repo actions', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
  });

  it('switches to the disable button once a repo is enabled', async () => {
    activateRepo.mockResolvedValue({ ...disabledRepo, active: true });
    const wrapper = mountButtons();

    await button(wrapper, 'repo.settings.actions.enable.enable')!.trigger('click');
    await flushPromises();
    await nextTick();

    expect(activateRepo).toHaveBeenCalledWith('remote-5', 2);
    expect(button(wrapper, 'repo.settings.actions.disable.disable')).toBeDefined();
    expect(button(wrapper, 'repo.settings.actions.enable.enable')).toBeUndefined();
  });

  it('keeps the enable button when enabling fails', async () => {
    activateRepo.mockRejectedValue(new Error('nope'));
    const wrapper = mountButtons();

    await button(wrapper, 'repo.settings.actions.enable.enable')!.trigger('click');
    await flushPromises();

    expect(button(wrapper, 'repo.settings.actions.enable.enable')).toBeDefined();
  });

  it('marks the repo inactive in the available list when disabling', async () => {
    deleteRepo.mockResolvedValue({});
    const wrapper = mountButtons();
    const store = useRepoStore();
    store.setRepo({ ...disabledRepo, active: true });
    store.availableRepos = [{ ...disabledRepo, active: true }];
    await nextTick();

    await button(wrapper, 'repo.settings.actions.disable.disable')!.trigger('click');
    await flushPromises();

    expect(deleteRepo).toHaveBeenCalledWith(5, false);
    expect(store.availableRepos?.[0].active).toBe(false);
    expect(replace).toHaveBeenCalledWith({ name: 'repos' });
  });

  it('names the repository and says what goes in the delete question', () => {
    const dialog = mountButtons().find('[data-testid="repo-delete-dialog"]').text();

    expect(dialog).toContain('repo.settings.actions.delete.confirm_title {"name":"acme/gateway"}');
    expect(dialog).toContain('repo.settings.actions.delete.confirm_loss');
  });

  it('deletes only once the repository name was typed exactly', async () => {
    deleteRepo.mockResolvedValue(undefined);
    const wrapper = mountButtons();
    const confirm = wrapper.find<HTMLButtonElement>('[data-testid="repo-delete-confirm"]');
    const input = wrapper.find('[data-testid="repo-delete-confirmation"]');

    expect(confirm.element.disabled).toBe(true);
    await input.setValue('acme/GATEWAY');
    expect(confirm.element.disabled).toBe(true);

    await input.setValue('acme/gateway');
    expect(confirm.element.disabled).toBe(false);
    await confirm.trigger('click');
    await flushPromises();

    expect(deleteRepo).toHaveBeenCalledWith(5);
  });

  it('rotates the webhook secret once confirmed', async () => {
    rotateRepoWebhookSecret.mockResolvedValue(undefined);
    const wrapper = mountButtons();
    const dialog = wrapper.find('[data-testid="repo-rotate-webhook-dialog"]');

    expect(dialog.text()).toContain(
      'repo.settings.actions.rotate_webhook_secret.confirm_title {"name":"acme/gateway"}',
    );
    expect(rotateRepoWebhookSecret).not.toHaveBeenCalled();

    await wrapper.find('[data-testid="repo-rotate-webhook-confirm"]').trigger('click');
    await flushPromises();

    expect(rotateRepoWebhookSecret).toHaveBeenCalledWith(5);
  });
});
