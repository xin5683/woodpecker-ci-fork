import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';

import { WebhookEvents } from '~/lib/api/types';
import type { Repo, RepoPermissions, PipelineStatus } from '~/lib/api/types';

import RepoItem from './RepoItem.vue';

const loadRepoPermissions = vi.fn();
const getPipelineList = vi.fn();
const deleteRepo = vi.fn();
const restartPipeline = vi.fn();
const cancelPipeline = vi.fn();
const setRepoActive = vi.fn();
const setRepoHidden = vi.fn();

let triggerIntersection: () => Promise<void>;

vi.mock('@vueuse/core', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vueuse/core')>()),
  useIntersectionObserver: (_target: unknown, onChange: (entries: { isIntersecting: boolean }[]) => Promise<void>) => {
    triggerIntersection = async () => onChange([{ isIntersecting: true }]);
    return { stop: vi.fn() };
  },
}));

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: ref('en') }) }));

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getPipelineList, deleteRepo, restartPipeline, cancelPipeline }),
}));

vi.mock('~/compositions/useForges', () => ({ useForges: () => ({ getForgeById: () => undefined }) }));
vi.mock('~/compositions/useLoadingOverlay', () => ({ useLoadingOverlay: () => ({}) }));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify: vi.fn() }) }));
vi.mock('~/compositions/usePipeline', () => ({
  default: () => ({ prettyRef: ref('main'), shortMessage: ref(''), duration: ref(''), startDate: ref('') }),
}));
vi.mock('~/store/repos', () => ({
  useRepoStore: () => ({ setRepo: vi.fn(), setRepoActive, setRepoHidden, loadRepoPermissions }),
}));

const repo = {
  id: 7,
  owner: 'devxy',
  name: 'ansible-database',
  active: true,
  forge_id: 1,
  last_pipeline: { number: 3, status: 'success', created: 1700000000 },
} as unknown as Repo;

const passthrough = defineComponent({
  setup:
    (_, { slots }) =>
    () =>
      h('div', slots.default?.()),
});

function perms(overrides: Partial<RepoPermissions>): RepoPermissions {
  return { pull: true, push: false, admin: false, synced: 0, ...overrides };
}

async function mountCard(repository = repo, props: { canHide?: boolean } = {}) {
  const wrapper = mount(RepoItem, {
    props: { repo: repository, ...props },
    global: {
      mocks: { $t: (key: string) => key },
      stubs: {
        Transition: false,
        DropdownMenu: defineComponent({ template: '<div class="test-menu"><slot /></div>' }),
        DropdownMenuTrigger: passthrough,
        DropdownMenuContent: passthrough,
        DropdownMenuItem: defineComponent({
          props: ['disabled'],
          emits: ['select'],
          template: '<div role="menuitem" :disabled="disabled || undefined" @click="$emit(\'select\')"><slot /></div>',
        }),
        ListItem: passthrough,
        PipelineStatusIcon: true,
        RouterLink: passthrough,
        HoverCard: passthrough,
        HoverCardTrigger: passthrough,
        HoverCardContent: passthrough,
        RecentRunRow: true,
        TooltipProvider: passthrough,
        Tooltip: passthrough,
        TooltipTrigger: passthrough,
        TooltipContent: passthrough,
        Dialog: defineComponent({
          props: ['open'],
          setup:
            (props, { slots }) =>
            () =>
              props.open === true ? h('section', { role: 'dialog' }, slots.default?.()) : null,
        }),
        DialogContent: passthrough,
        DialogHeader: passthrough,
        DialogFooter: passthrough,
        DialogTitle: passthrough,
        DialogDescription: passthrough,
        Icon: defineComponent({ props: ['name'], template: '<i :data-icon="name" />' }),
      },
    },
  });
  await triggerIntersection();
  await flushPromises();
  return wrapper;
}

const hasIcon = (wrapper: Awaited<ReturnType<typeof mountCard>>, name: string) =>
  wrapper.find(`[data-icon="${name}"]`).exists();

const menuItem = (wrapper: Awaited<ReturnType<typeof mountCard>>, icon: string) =>
  wrapper.findAll('[role="menuitem"]').find((item) => item.find(`[data-icon="${icon}"]`).exists())!;

describe('repoItem permissions', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    getPipelineList.mockResolvedValue([]);
  });

  it('hides the disable and rerun buttons for a read-only user', async () => {
    loadRepoPermissions.mockResolvedValue(perms({}));
    const wrapper = await mountCard();

    expect(loadRepoPermissions).toHaveBeenCalledWith(7);
    expect(hasIcon(wrapper, 'ph:power')).toBe(false);
    expect(hasIcon(wrapper, 'ph:arrow-counter-clockwise')).toBe(false);
  });

  it('shows rerun but not disable for a user with push access', async () => {
    loadRepoPermissions.mockResolvedValue(perms({ push: true }));
    const wrapper = await mountCard();

    expect(hasIcon(wrapper, 'ph:power')).toBe(false);
    expect(hasIcon(wrapper, 'ph:arrow-counter-clockwise')).toBe(true);
  });

  it('shows both buttons for a repo admin', async () => {
    loadRepoPermissions.mockResolvedValue(perms({ push: true, admin: true }));
    const wrapper = await mountCard();

    expect(hasIcon(wrapper, 'ph:power')).toBe(true);
    expect(hasIcon(wrapper, 'ph:arrow-counter-clockwise')).toBe(true);
  });

  it('keeps the buttons hidden when the permission lookup fails', async () => {
    loadRepoPermissions.mockResolvedValue(null);
    const wrapper = await mountCard();

    expect(hasIcon(wrapper, 'ph:power')).toBe(false);
    expect(hasIcon(wrapper, 'ph:arrow-counter-clockwise')).toBe(false);
    expect(getPipelineList).toHaveBeenCalled();
  });
});

describe('repo disable confirmation', () => {
  it('waits for confirmation and leaves dismissal without a request', async () => {
    vi.clearAllMocks();
    getPipelineList.mockResolvedValue([]);
    loadRepoPermissions.mockResolvedValue(perms({ admin: true }));
    const wrapper = await mountCard();
    await menuItem(wrapper, 'ph:power').trigger('click');
    expect(deleteRepo).not.toHaveBeenCalled();
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true);
    await wrapper.find('[role="dialog"] button').trigger('click');
    expect(deleteRepo).not.toHaveBeenCalled();
    expect(setRepoActive).not.toHaveBeenCalled();
    await menuItem(wrapper, 'ph:power').trigger('click');
    await wrapper.findAll('[role="dialog"] button').at(-1)!.trigger('click');
    await flushPromises();
    expect(deleteRepo).toHaveBeenCalledExactlyOnceWith(7, false);
    expect(setRepoActive).toHaveBeenCalledWith(expect.objectContaining({ id: 7 }), false);
  });
});

describe('repo rerun progress', () => {
  it('allows one request at a time and keeps showing progress on the row', async () => {
    vi.clearAllMocks();
    getPipelineList.mockResolvedValue([]);
    loadRepoPermissions.mockResolvedValue(perms({ push: true }));
    let resolveRestart!: () => void;
    restartPipeline.mockImplementationOnce(
      async () =>
        new Promise<void>((resolve) => {
          resolveRestart = resolve;
        }),
    );
    const wrapper = await mountCard();
    const item = menuItem(wrapper, 'ph:arrow-counter-clockwise');
    const trigger = wrapper.find('[aria-label="list_rows.repo_actions"]');
    await item.trigger('click');
    await item.trigger('click');
    expect(restartPipeline).toHaveBeenCalledExactlyOnceWith(7, '3');
    expect(item.attributes('disabled')).toBeDefined();
    expect(trigger.attributes('aria-busy')).toBe('true');
    expect(trigger.find('[data-icon="spinner"]').exists()).toBe(true);
    resolveRestart();
    await flushPromises();
    expect(item.attributes('disabled')).toBeUndefined();
    expect(trigger.attributes('aria-busy')).toBe('false');
  });
});

describe('repository failure context', () => {
  it('shows the commit when failed step details are absent', async () => {
    loadRepoPermissions.mockResolvedValue(perms({}));
    const wrapper = await mountCard({
      ...repo,
      last_pipeline: { ...repo.last_pipeline!, status: 'failure', title: 'Fix request limits' },
    });
    expect(wrapper.find('.repo-commit').text()).toContain('Fix request limits');
    expect(wrapper.find('.repo-ref').text()).toBe('main');
    expect(wrapper.find('.repo-ref [data-icon="branch"]').exists()).toBe(true);
  });
});

describe('repository ref identity', () => {
  it('uses the PR source branch from the list payload', async () => {
    const wrapper = await mountCard({
      ...repo,
      last_pipeline: { ...repo.last_pipeline!, event: WebhookEvents.PullRequest, branch: 'feat/tenant-isolation' },
    });
    expect(wrapper.find('.repo-ref').text()).toBe('feat/tenant-isolation');
  });
});

describe('repository status words', () => {
  it.each([
    'success',
    'failure',
    'error',
    'blocked',
    'running',
    'started',
    'pending',
    'preparing',
    'declined',
    'killed',
    'skipped',
  ] as PipelineStatus[])('spells out the %s state of the latest run beside its icon and number', async (status) => {
    const wrapper = await mountCard({ ...repo, last_pipeline: { ...repo.last_pipeline!, status } });
    expect(wrapper.find('.repo-state').text()).toBe(`repo.pipeline.status.${status}`);
    expect(wrapper.find('.repo-number').text()).toBe(`#${repo.last_pipeline!.number}`);
    expect(wrapper.find('.repo-status').attributes('aria-label')).toContain(`repo.pipeline.status.${status}`);
  });

  it('marks a failure by its word and icon, not a coloured border', async () => {
    const wrapper = await mountCard({ ...repo, last_pipeline: { ...repo.last_pipeline!, status: 'failure' } });
    expect(
      wrapper.findAll('[class*="border-l-"]').filter((node) => /border-l-(?!0)/.test(node.classes().join(' '))),
    ).toHaveLength(0);
  });
});

describe('repository primary destination', () => {
  it.each(['failure', 'error'] as PipelineStatus[])(
    'opens the %s pipeline from the row but keeps a distinct repository link',
    async (status) => {
      const wrapper = await mountCard({ ...repo, last_pipeline: { ...repo.last_pipeline!, status } });
      expect(wrapper.find('.repo-commit').classes()).toContain('primary-link');
      expect(wrapper.find('.repo-name').classes()).not.toContain('primary-link');
      expect(wrapper.find('.repo-name').classes()).not.toContain('underline');
      expect(wrapper.find('[data-list-row]').attributes('aria-label')).toBe('list_rows.open_failed_repo_pipeline');
    },
  );

  it('opens the repository for a passing row', async () => {
    const wrapper = await mountCard();
    expect(wrapper.find('.repo-name').classes()).toContain('primary-link');
    expect(wrapper.find('.repo-commit').classes()).not.toContain('primary-link');
    expect(wrapper.find('[data-list-row]').attributes('aria-label')).toBe('list_rows.open_repo');
  });
});

describe('repository cancel', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    getPipelineList.mockResolvedValue([]);
    cancelPipeline.mockResolvedValue(undefined);
  });

  const running = { ...repo, last_pipeline: { ...repo.last_pipeline!, status: 'running' as PipelineStatus } };

  it('stops the latest run from the row after asking', async () => {
    loadRepoPermissions.mockResolvedValue(perms({ push: true }));
    const wrapper = await mountCard(running);

    const button = wrapper.find('[data-testid="repo-cancel"]');
    expect(button.text()).toBe('repo.pipeline.actions.cancel');
    await button.trigger('click');
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true);
    expect(cancelPipeline).not.toHaveBeenCalled();

    await wrapper.findAll('[role="dialog"] button').at(-1)!.trigger('click');
    await flushPromises();
    expect(cancelPipeline).toHaveBeenCalledExactlyOnceWith(7, 3);
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false);
  });

  it('offers it only with push access and while the latest run is in flight', async () => {
    loadRepoPermissions.mockResolvedValue(perms({}));
    expect((await mountCard(running)).find('[data-testid="repo-cancel"]').exists()).toBe(false);

    loadRepoPermissions.mockResolvedValue(perms({ push: true }));
    expect((await mountCard()).find('[data-testid="repo-cancel"]').exists()).toBe(false);
  });
});

describe('repository list removal', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    getPipelineList.mockResolvedValue([]);
    loadRepoPermissions.mockResolvedValue(perms({}));
  });

  it('is offered only for repos on the user list', async () => {
    const wrapper = await mountCard(repo);
    expect(hasIcon(wrapper, 'ph:eye-slash')).toBe(false);
  });

  it('removes a listed repo and brings a removed one back', async () => {
    let finish!: () => void;
    setRepoHidden.mockReturnValue(
      new Promise<void>((resolve) => {
        finish = resolve;
      }),
    );
    const wrapper = await mountCard(repo, { canHide: true });
    expect(wrapper.text()).not.toContain('repositories.hidden_badge');

    await menuItem(wrapper, 'ph:eye-slash').trigger('click');
    expect(setRepoHidden).toHaveBeenCalledWith(repo, true);
    expect(hasIcon(wrapper, 'spinner')).toBe(true);
    finish();
    await flushPromises();
    expect(hasIcon(wrapper, 'spinner')).toBe(false);

    setRepoHidden.mockResolvedValue(undefined);
    const removed = await mountCard({ ...repo, hidden: true }, { canHide: true });
    expect(removed.text()).toContain('repositories.hidden_badge');
    await menuItem(removed, 'ph:eye').trigger('click');
    expect(setRepoHidden).toHaveBeenLastCalledWith(expect.objectContaining({ id: repo.id }), false);
  });
});
