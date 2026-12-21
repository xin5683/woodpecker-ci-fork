import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import AdminMaintenance from './AdminMaintenance.vue';

const runMaintenanceNow = vi.fn();
const updateMaintenanceConfigByAction = vi.fn();
const config = {
  enabled: true,
  schedule: '0 5 * * *',
  total_runs: 1,
  last_run: '',
  docker_cleanup_available: true,
  kubernetes_cleanup_available: false,
  dry_run: false,
};

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({
    runMaintenanceNow,
    updateMaintenanceConfigByAction,
    getMaintenanceConfigByAction: vi.fn().mockResolvedValue(config),
    getMaintenanceLogs: vi.fn().mockResolvedValue([]),
    getMaintenanceStats: vi.fn().mockResolvedValue(null),
  }),
}));

vi.mock('~/compositions/usePermissions', () => ({ default: () => ({ can: () => true }) }));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify: vi.fn() }) }));
vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: () => {} }));
vi.mock('~/compositions/useDate', () => ({ useDate: () => ({ toLocaleString: () => '' }) }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

const stubs = { Settings: { template: '<div><slot name="headerActions" /><slot /></div>' } };

function buttonsNamed(label: string) {
  return [...document.body.querySelectorAll('button')].filter((button) => button.textContent?.trim() === label);
}

async function mountMaintenance() {
  mount(AdminMaintenance, {
    attachTo: document.body,
    global: { mocks: { $t: (key: string) => key }, stubs },
  });
  await flushPromises();
}

describe('adminMaintenance run now', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    runMaintenanceNow.mockResolvedValue({});
  });

  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('starts no job before it is confirmed', async () => {
    await mountMaintenance();

    const runButtons = buttonsNamed('admin.settings.maintenance.run_now');
    expect(runButtons.length).toBeGreaterThan(0);
    runButtons[0].click();
    await flushPromises();

    expect(document.querySelector('[role="alertdialog"]')?.textContent).toContain(
      'admin.settings.maintenance.confirm.vacuum',
    );
    expect(runMaintenanceNow).not.toHaveBeenCalled();
  });

  it('starts the job once confirmed', async () => {
    await mountMaintenance();

    buttonsNamed('admin.settings.maintenance.run_now')[0].click();
    await flushPromises();
    document.querySelector<HTMLElement>('[data-testid="maintenance-confirm-run"]')?.click();
    await flushPromises();

    expect(runMaintenanceNow).toHaveBeenCalledWith('vacuumLogTable');
  });
});

describe('adminMaintenance kubernetes dry run', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    updateMaintenanceConfigByAction.mockImplementation(async (_action, body) => ({ ...config, ...body }));
  });

  afterEach(() => {
    config.kubernetes_cleanup_available = false;
    config.dry_run = false;
    document.body.innerHTML = '';
  });

  it('shows the stored scheduled dry run and saves a change to it alone', async () => {
    config.kubernetes_cleanup_available = true;
    config.dry_run = true;
    await mountMaintenance();

    const dryRun = document.querySelector<HTMLElement>('[data-testid="maintenance-k8s-dry-run"]');
    expect(dryRun?.getAttribute('aria-checked')).toBe('true');

    dryRun?.click();
    await flushPromises();
    document.querySelector<HTMLButtonElement>('[data-testid="maintenance-save"]')?.click();
    await flushPromises();

    expect(updateMaintenanceConfigByAction).toHaveBeenCalledWith(
      'kubernetes_cleanup',
      expect.objectContaining({ dry_run: false }),
      { silent: true },
    );
  });
});

describe('adminMaintenance save bar', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    updateMaintenanceConfigByAction.mockImplementation(async (_action, body) => ({ ...config, ...body }));
  });

  afterEach(() => {
    document.body.innerHTML = '';
  });

  const saveButton = () => document.querySelector<HTMLButtonElement>('[data-testid="maintenance-save"]');

  it('shows its save control only once something changes', async () => {
    await mountMaintenance();

    expect(saveButton()).toBeNull();
  });

  it('discards an edit back to the stored schedule', async () => {
    await mountMaintenance();
    const schedule = document.querySelector<HTMLInputElement>(
      'input[aria-label$="admin.settings.maintenance.schedule"]',
    );
    schedule!.value = '0 6 * * *';
    schedule!.dispatchEvent(new Event('input'));
    await flushPromises();

    document.querySelector<HTMLElement>('[data-testid="form-discard"]')?.click();
    await flushPromises();

    expect(schedule?.value).toBe('0 5 * * *');
    expect(saveButton()).toBeNull();
  });

  it('saves only the jobs that changed', async () => {
    await mountMaintenance();

    const schedule = document.querySelector<HTMLInputElement>(
      'input[aria-label$="admin.settings.maintenance.schedule"]',
    );
    schedule!.value = '0 6 * * *';
    schedule!.dispatchEvent(new Event('input'));
    await flushPromises();

    expect(saveButton()?.disabled).toBe(false);
    saveButton()?.click();
    await flushPromises();

    expect(updateMaintenanceConfigByAction).toHaveBeenCalledTimes(1);
    expect(updateMaintenanceConfigByAction).toHaveBeenCalledWith(
      'vacuum',
      expect.objectContaining({ schedule: '0 6 * * *' }),
      { silent: true },
    );
  });
});
