import { flushPromises, mount } from '@vue/test-utils';
import type { VueWrapper } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { AdminCaches as AdminCachesResponse, BuildCacheOrgSummary } from '~/lib/api/types';

import RowActions from '~/components/layout/RowActions.vue';

import AdminCaches from './AdminCaches.vue';

const getAdminCaches = vi.fn();
const runAdminCacheCleanup = vi.fn();
const deleteAdminCacheOrgArtifacts = vi.fn();
const deleteAdminCacheOrg = vi.fn();
const putAdminCacheOrg = vi.fn();
const notify = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({
    getAdminCaches,
    runAdminCacheCleanup,
    deleteAdminCacheOrg,
    deleteAdminCacheOrgArtifacts,
    putAdminCacheOrg,
  }),
}));

vi.mock('~/compositions/usePermissions', () => ({
  default: () => ({ can: (p: string) => p === 'maintenance:write' || p === 'maintenance:read' }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify }),
}));

vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: () => {} }));

const GiB = 1024 ** 3;

// Row actions live in a dropdown menu, so select one through its props.
async function selectRowAction(wrapper: Pick<VueWrapper, 'findAllComponents'>, row: number, label: string) {
  const actions = wrapper.findAllComponents(RowActions)[row].props('actions') as {
    label: string;
    onSelect: () => void;
  }[];
  actions.find((action) => action.label === label)!.onSelect();
  await flushPromises();
}
const usage = { hits: 3, partial_hits: 0, misses: 1, denied: 0, saves: 1, egress: GiB, ingress: GiB };

function org(overrides: Partial<BuildCacheOrgSummary>): BuildCacheOrgSummary {
  return {
    org_id: 1,
    name: 'acme',
    is_user: false,
    size: GiB,
    entries: 2,
    repos: 1,
    bucket_size: 0,
    bucket_entries: 0,
    usage,
    egress_month: GiB,
    bucket_egress_month: 0,
    artifact_size: 0,
    artifact_entries: 0,
    artifact_egress_month: 0,
    settings: {
      org_id: 1,
      max_size: 0,
      max_egress: 0,
      ttl: 0,
      artifact_max_size: 0,
      artifact_max_egress: 0,
      artifact_retention_days: 0,
      artifacts_disabled: false,
      updated: 0,
    },
    limits: {
      max_size: 2 * GiB,
      max_egress: 10 * GiB,
      ttl: 604800,
      artifact_max_size: 0,
      artifact_max_egress: 0,
      artifact_retention_days: 90,
      artifacts_disabled: false,
    },
    ...overrides,
  };
}

const response: AdminCachesResponse = {
  enabled: true,
  overview: {
    defaults: {
      max_size: 2 * GiB,
      max_egress: 10 * GiB,
      ttl: 604800,
      artifact_max_size: 0,
      artifact_max_egress: 0,
      artifact_retention_days: 90,
      artifacts_disabled: false,
    },
    max_repo_size: 10 * GiB,
    max_total_size: 0,
    allow_buckets: true,
    artifacts_enabled: false,
    size: 2 * GiB,
    entries: 3,
    bucket_size: 0,
    bucket_entries: 0,
    usage,
    egress_month: 12 * GiB,
    orgs: [
      org({}),
      org({
        org_id: 2,
        name: 'jdoe',
        is_user: true,
        egress_month: 12 * GiB,
        settings: {
          org_id: 2,
          max_size: 0,
          max_egress: 0,
          ttl: 3600,
          artifact_max_size: 0,
          artifact_max_egress: 0,
          artifact_retention_days: 0,
          artifacts_disabled: false,
          updated: 1,
        },
        limits: {
          max_size: 2 * GiB,
          max_egress: 10 * GiB,
          ttl: 3600,
          artifact_max_size: 0,
          artifact_max_egress: 0,
          artifact_retention_days: 90,
          artifacts_disabled: false,
        },
      }),
    ],
  },
};

async function mountCaches() {
  const wrapper = mount(AdminCaches, {
    global: {
      stubs: { Settings: { template: '<div><slot name="headerActions" /><slot /></div>' }, CacheDailyChart: true },
    },
  });
  await flushPromises();
  return wrapper;
}

describe('admin caches', () => {
  beforeEach(() => {
    getAdminCaches.mockReset();
    runAdminCacheCleanup.mockReset();
    deleteAdminCacheOrgArtifacts.mockReset();
    deleteAdminCacheOrg.mockReset();
    document.body.innerHTML = '';
    putAdminCacheOrg.mockReset();
    notify.mockReset();
  });

  it('explains that caching is disabled', async () => {
    getAdminCaches.mockResolvedValue({ enabled: false });
    const wrapper = await mountCaches();
    expect(wrapper.find('[data-testid="admin-caches-disabled"]').exists()).toBe(true);
  });

  it('lists every owner with its hit rate, retention and custom limits', async () => {
    getAdminCaches.mockResolvedValue(response);
    const wrapper = await mountCaches();

    const rows = wrapper.findAll('[data-testid="cache-org-row"]');
    expect(rows).toHaveLength(2);
    expect(rows[0].text()).toContain('acme');
    expect(rows[0].text()).toContain('75%');
    expect(rows[0].text()).toContain('7d');
    expect(rows[1].text()).toContain('caches.admin.custom_limits');
    expect(rows[1].text()).toContain('1h');
    expect(rows[1].find('.text-destructive').text()).toContain('12 GB');
  });

  it('runs the cleanup and reports what it removed', async () => {
    getAdminCaches.mockResolvedValue(response);
    runAdminCacheCleanup.mockResolvedValue({ removed: 4, freed: GiB, artifacts_removed: 2, artifacts_freed: GiB });
    const wrapper = await mountCaches();

    await wrapper.get('[data-testid="run-cache-cleanup"]').trigger('click');
    await flushPromises();

    expect(runAdminCacheCleanup).toHaveBeenCalled();
    expect(notify).toHaveBeenCalledWith(expect.objectContaining({ type: 'success' }));
    expect(notify.mock.calls[0][0].title).toContain('caches.artifacts.notify_removed');
    expect(getAdminCaches).toHaveBeenCalledTimes(2);
  });

  it('offers no limits or purge for repositories without an owner', async () => {
    const overview = response.overview!;
    getAdminCaches.mockResolvedValue({ ...response, overview: { ...overview, orgs: [org({ org_id: 0, name: '' })] } });
    const wrapper = await mountCaches();

    const row = wrapper.get('[data-testid="cache-org-row"]');
    expect(wrapper.getComponent(RowActions).props('actions')).toEqual([]);
    expect(row.findAll('button')).toHaveLength(1);
  });

  it('purges the caches of an org after confirmation', async () => {
    getAdminCaches.mockResolvedValue(response);
    deleteAdminCacheOrg.mockResolvedValue({ removed: 2, freed: GiB, artifacts_removed: 0, artifacts_freed: 0 });
    const wrapper = await mountCaches();

    await selectRowAction(wrapper, 0, 'caches.purge');
    document.body.querySelector<HTMLElement>('[data-testid="confirm-purge-org-caches"]')!.click();
    await flushPromises();

    // The dialog closes before the click handler runs; the target must survive that.
    expect(deleteAdminCacheOrg).toHaveBeenCalledWith(1);
    expect(notify.mock.calls[0][0].title).toContain('caches.notify_removed');
  });

  it('purges the artifacts of an org and marks orgs with artifacts disabled', async () => {
    const overview = response.overview!;
    const withArtifacts = org({
      artifact_entries: 3,
      artifact_size: GiB,
      settings: { ...org({}).settings, artifacts_disabled: true },
    });
    getAdminCaches.mockResolvedValue({
      ...response,
      overview: { ...overview, artifacts_enabled: true, orgs: [withArtifacts] },
    });
    deleteAdminCacheOrgArtifacts.mockResolvedValue({
      removed: 0,
      freed: 0,
      artifacts_removed: 3,
      artifacts_freed: GiB,
    });
    const wrapper = await mountCaches();

    const row = wrapper.get('[data-testid="cache-org-row"]');
    expect(row.find('[data-testid="org-artifacts-disabled"]').exists()).toBe(true);
    expect(row.text()).toContain('caches.admin.custom_limits');

    await selectRowAction(wrapper, 0, 'caches.artifacts.purge');
    document.body.querySelector<HTMLElement>('[data-testid="confirm-purge-org-caches"]')!.click();
    await flushPromises();

    expect(deleteAdminCacheOrgArtifacts).toHaveBeenCalledWith(1);
    expect(notify.mock.calls[0][0].title).toContain('caches.artifacts.notify_removed');
    expect(notify.mock.calls[0][0].title).not.toContain('caches.notify_removed');
  });

  it('saves the artifact retention and switch of an org', async () => {
    const overview = response.overview!;
    getAdminCaches.mockResolvedValue({
      ...response,
      overview: { ...overview, artifacts_enabled: true, orgs: [org({})] },
    });
    putAdminCacheOrg.mockResolvedValue({});
    const wrapper = await mountCaches();

    await selectRowAction(wrapper, 0, 'caches.admin.edit_limits');
    const retention = document.body.querySelector<HTMLInputElement>('[data-testid="artifact-retention"]')!;
    retention.value = '7';
    retention.dispatchEvent(new Event('input'));
    document.body.querySelector<HTMLElement>('[data-testid="artifacts-disabled"]')!.click();
    await flushPromises();
    document.body.querySelector<HTMLElement>('[data-testid="save-cache-limits"]')!.click();
    await flushPromises();

    expect(putAdminCacheOrg).toHaveBeenCalledWith(
      1,
      expect.objectContaining({ artifact_retention_days: 7, artifacts_disabled: true }),
      { silent: true },
    );
  });
});
