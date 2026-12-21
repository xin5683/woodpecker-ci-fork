import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick, ref } from 'vue';

import { useGlobalDialogs } from '~/compositions/useGlobalDialogs';
import type { Repo } from '~/lib/api/types';
import { useRepoStore } from '~/store/repos';

import AddRepositoryDialog from './AddRepositoryDialog.vue';

const apiClient = vi.hoisted(() => ({
  activateRepo: vi.fn(),
  getAvailableRepos: vi.fn(),
  getUserForges: vi.fn(),
  getUserImportableRepos: vi.fn(),
  getUserImportPreview: vi.fn(),
  importRepoSettings: vi.fn(),
}));
const notify = vi.hoisted(() => vi.fn());
const push = vi.hoisted(() => vi.fn());

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }));
vi.mock('~/compositions/useApiClient', () => ({ default: () => apiClient }));
vi.mock('~/compositions/useConfig', () => ({ default: () => ({ rootPath: '' }) }));
vi.mock('~/compositions/useForges', () => ({
  useForges: () => ({ forges: ref([]), getForgeById: () => undefined }),
}));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify }) }));

const target = { id: 0, forge_id: 2, forge_remote_id: '99', full_name: 'acme/new', owner: 'acme', active: false };
const source = { id: 7, forge_id: 1, forge_remote_id: '11', full_name: 'acme/old', owner: 'acme', active: true };

interface DialogVm {
  showImportDialog: boolean;
  selectedSourceRepoId: string;
  activatedRepoId: number | null;
  repos: (typeof target)[];
  startMigration: (repo: typeof target) => Promise<void>;
  performImport: () => Promise<void>;
  resetImportState: () => void;
}

const mounted: { unmount: () => void }[] = [];

function track<T extends { unmount: () => void }>(wrapper: T) {
  mounted.push(wrapper);
  return wrapper;
}

async function openDialog() {
  const wrapper = track(
    mount(AddRepositoryDialog, {
      global: {
        mocks: { $t: (key: string) => key },
        stubs: { teleport: true, Dialog: { template: '<div />' } },
      },
    }),
  );
  useGlobalDialogs().repositoryDialog.open();
  await flushPromises();
  return wrapper.vm as unknown as DialogVm;
}

async function migrateWithSource(vm: DialogVm) {
  await vm.startMigration(target);
  vm.selectedSourceRepoId = String(source.id);
  await flushPromises();
}

beforeEach(() => {
  setActivePinia(createPinia());
});

// The open state is a module-level singleton, so a dialog left mounted would
// react to the next test's open and consume its mocked responses.
afterEach(async () => {
  useGlobalDialogs().repositoryDialog.close();
  await flushPromises();
  mounted.splice(0).forEach((wrapper) => wrapper.unmount());
});

describe('addRepositoryDialog migration', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useGlobalDialogs().repositoryDialog.close();
    apiClient.getUserForges.mockResolvedValue([]);
    apiClient.getAvailableRepos.mockResolvedValue([target, source]);
    apiClient.getUserImportableRepos.mockResolvedValue([source]);
    apiClient.getUserImportPreview.mockResolvedValue({ secret_count: 1 });
    apiClient.activateRepo.mockResolvedValue({ id: 42 });
    apiClient.importRepoSettings.mockResolvedValue({ source_deleted: false });
  });

  it('opens the import view without enabling the repo', async () => {
    const vm = await openDialog();

    await migrateWithSource(vm);

    expect(vm.showImportDialog).toBe(true);
    expect(apiClient.getUserImportPreview).toHaveBeenCalledWith(source.id, target.forge_id, target.forge_remote_id);
    expect(apiClient.activateRepo).not.toHaveBeenCalled();
  });

  it('enables nothing when the user goes back', async () => {
    const vm = await openDialog();
    await migrateWithSource(vm);

    vm.resetImportState();

    expect(vm.showImportDialog).toBe(false);
    expect(apiClient.activateRepo).not.toHaveBeenCalled();
    expect(apiClient.importRepoSettings).not.toHaveBeenCalled();
  });

  it('stays in the import view when there is nothing to import from', async () => {
    apiClient.getUserImportableRepos.mockResolvedValue([]);
    const vm = await openDialog();

    await vm.startMigration(target);

    expect(vm.showImportDialog).toBe(true);
    expect(apiClient.activateRepo).not.toHaveBeenCalled();
    expect(push).not.toHaveBeenCalled();
  });

  it('enables the repo and then imports on confirmation', async () => {
    const vm = await openDialog();
    await migrateWithSource(vm);

    await vm.performImport();

    expect(apiClient.activateRepo).toHaveBeenCalledWith(target.forge_remote_id, target.forge_id);
    expect(apiClient.importRepoSettings).toHaveBeenCalledWith(
      42,
      expect.objectContaining({ source_repo_id: source.id }),
    );
    expect(push).toHaveBeenCalledWith({ name: 'repo', params: { repoId: 42 } });
  });

  it('does not import when enabling fails', async () => {
    apiClient.activateRepo.mockRejectedValue(new Error('not allowed'));
    const vm = await openDialog();
    await migrateWithSource(vm);

    await vm.performImport();

    expect(apiClient.importRepoSettings).not.toHaveBeenCalled();
    expect(notify).toHaveBeenCalledWith(expect.objectContaining({ text: 'not allowed', type: 'error' }));
    expect(vm.showImportDialog).toBe(true);
  });

  it('retries a failed import without enabling the repo again', async () => {
    apiClient.importRepoSettings.mockRejectedValueOnce(new Error('boom'));
    const vm = await openDialog();
    await migrateWithSource(vm);

    await vm.performImport();
    expect(vm.showImportDialog).toBe(true);
    expect(vm.repos[0].active).toBe(true);

    await vm.performImport();

    expect(apiClient.activateRepo).toHaveBeenCalledTimes(1);
    expect(apiClient.importRepoSettings).toHaveBeenCalledTimes(2);
    expect(push).toHaveBeenCalledWith({ name: 'repo', params: { repoId: 42 } });
  });

  it('returns to the repo list when reopened', async () => {
    const vm = await openDialog();
    await vm.startMigration(target);

    useGlobalDialogs().repositoryDialog.close();
    await flushPromises();
    useGlobalDialogs().repositoryDialog.open();
    await flushPromises();

    expect(vm.showImportDialog).toBe(false);
  });
});

function repo(id: number, active: boolean) {
  return { id, forge_id: 1, forge_remote_id: `remote-${id}`, owner: 'o', full_name: `o/r${id}`, active } as Repo;
}

const passthrough = { template: '<div><slot /></div>' };
// Rendered in place so the rows can be queried without a portal.
const stubs = {
  Dialog: passthrough,
  DialogContent: passthrough,
  DialogHeader: passthrough,
  DialogTitle: passthrough,
  DialogDescription: passthrough,
  Select: true,
  SearchInput: true,
  DropdownMenu: true,
  Combobox: true,
  Checkbox: {
    props: ['checked'],
    emits: ['update:checked'],
    template: '<input type="checkbox" :checked="checked" @click="$emit(\'update:checked\', !checked)" />',
  },
};

function mountDialog() {
  return track(mount(AddRepositoryDialog, { global: { stubs, mocks: { $t: (key: string) => key } } }));
}

async function openList() {
  useGlobalDialogs().repositoryDialog.open();
  await flushPromises();
}

async function closeDialog() {
  useGlobalDialogs().repositoryDialog.close();
  await flushPromises();
}

describe('addRepositoryDialog list', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    apiClient.getUserForges.mockResolvedValue([]);
  });

  it('shows a repo as enableable when it was disabled after the first open', async () => {
    apiClient.getAvailableRepos.mockResolvedValueOnce([repo(1, true)]);
    const wrapper = mountDialog();
    await openList();
    expect(wrapper.find('input[type="checkbox"]').exists()).toBe(false);
    await closeDialog();

    apiClient.getAvailableRepos.mockResolvedValueOnce([repo(1, false)]);
    await openList();

    expect(apiClient.getAvailableRepos).toHaveBeenCalledTimes(2);
    expect(wrapper.find('input[type="checkbox"]').exists()).toBe(true);
  });

  it('shows repos created on the forge after the first open', async () => {
    apiClient.getAvailableRepos.mockResolvedValueOnce([repo(1, true)]);
    const wrapper = mountDialog();
    await openList();
    await closeDialog();

    apiClient.getAvailableRepos.mockResolvedValueOnce([repo(1, true), repo(2, false)]);
    await openList();

    expect(wrapper.text()).toContain('o/r2');
  });

  it('keeps the list on screen and shows an indicator while refreshing', async () => {
    apiClient.getAvailableRepos.mockResolvedValueOnce([repo(1, true)]);
    const wrapper = mountDialog();
    await openList();
    expect(wrapper.find('[data-testid="repos-refreshing"]').exists()).toBe(false);
    await closeDialog();

    let finishRefresh!: (repos: Repo[]) => void;
    apiClient.getAvailableRepos.mockReturnValueOnce(
      new Promise((resolve) => {
        finishRefresh = resolve;
      }),
    );
    await openList();

    expect(wrapper.text()).toContain('o/r1');
    expect(wrapper.find('[data-testid="repos-refreshing"]').exists()).toBe(true);

    finishRefresh([repo(1, true)]);
    await flushPromises();

    expect(wrapper.find('[data-testid="repos-refreshing"]').exists()).toBe(false);
  });

  it('keeps the list and reports the error when a refresh fails', async () => {
    apiClient.getAvailableRepos.mockResolvedValueOnce([repo(1, true)]);
    const wrapper = mountDialog();
    await openList();
    await closeDialog();

    apiClient.getAvailableRepos.mockRejectedValueOnce(new Error('forge down'));
    await openList();

    expect(wrapper.text()).toContain('o/r1');
    expect(notify).toHaveBeenCalledWith(expect.objectContaining({ type: 'error' }));
  });

  it('drops a selected repo once a refresh shows it is already enabled', async () => {
    apiClient.getAvailableRepos.mockResolvedValueOnce([repo(1, false), repo(2, false)]);
    const wrapper = mountDialog();
    await openList();
    await wrapper.findAll('input[type="checkbox"]')[0].trigger('click');
    await wrapper.findAll('input[type="checkbox"]')[1].trigger('click');
    await nextTick();
    expect(wrapper.text()).toContain('repo.enable.enable_selected');

    apiClient.getAvailableRepos.mockResolvedValueOnce([repo(1, true), repo(2, false)]);
    await useRepoStore().loadAvailableRepos();
    await nextTick();

    const checkboxes = wrapper.findAll<HTMLInputElement>('input[type="checkbox"]');
    expect(checkboxes).toHaveLength(1);
    expect(checkboxes[0].element.checked).toBe(true);
  });
});
