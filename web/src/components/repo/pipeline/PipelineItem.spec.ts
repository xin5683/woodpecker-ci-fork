import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';

import { WebhookEvents } from '~/lib/api/types';
import type { Pipeline, RepoPermissions } from '~/lib/api/types';

import PipelineItem from './PipelineItem.vue';

const cancelPipeline = vi.fn();
const restartPipeline = vi.fn();
const push = vi.fn();
const notify = vi.fn();
const permissions = ref<Partial<RepoPermissions>>({});

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: ref('en') }) }));
vi.mock('vue-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-router')>()),
  useRouter: () => ({ push }),
}));
vi.mock('~/compositions/useApiClient', () => ({ default: () => ({ cancelPipeline, restartPipeline }) }));
vi.mock('~/compositions/useInjectProvide', () => ({
  requiredInject: (key: string) => (key === 'repo-permissions' ? permissions : ref({ id: 7 })),
}));
vi.mock('~/compositions/useLoadingOverlay', () => ({ useLoadingOverlay: () => ({}) }));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify }) }));
vi.mock('~/compositions/usePipeline', () => ({
  default: () => ({
    startDate: ref(''),
    duration: ref(''),
    message: ref(''),
    prettyRef: ref(''),
    created: ref(''),
  }),
}));

const passthrough = defineComponent({
  setup:
    (_, { slots }) =>
    () =>
      h('div', slots.default?.()),
});

function mountItem(status: string, overrides: Partial<Pipeline> = {}) {
  return mount(PipelineItem, {
    props: {
      pipeline: {
        number: 3,
        status,
        created: 1700000000,
        started: 1700000000,
        finished: 1700000065,
        title: 'Fix tenant routing',
        commit: 'abcdef1234',
        ...overrides,
      } as unknown as Pipeline,
    },
    global: {
      mocks: { $t: (key: string) => key },
      stubs: {
        DropdownMenu: passthrough,
        DropdownMenuTrigger: passthrough,
        DropdownMenuContent: passthrough,
        DropdownMenuItem: defineComponent({
          props: ['disabled'],
          template: '<div role="menuitem" :disabled="disabled || undefined"><slot /></div>',
        }),
        ListItem: passthrough,
        RouterLink: true,
        InlineMarkdown: true,
        UserAvatar: true,
        PipelineStatusIcon: true,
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
}

const CANCEL = '[data-icon="ph:square"]';
const RERUN = '[data-icon="ph:arrow-counter-clockwise"]';
const HIDE = '[data-icon="ph:eye-slash"]';

describe('pipelineItem permissions', () => {
  it('hides cancel and rerun without push access but keeps the local hide action', () => {
    permissions.value = { pull: true, push: false };

    const running = mountItem('running');
    expect(running.find(CANCEL).exists()).toBe(false);
    expect(running.find(HIDE).exists()).toBe(true);

    expect(mountItem('success').find(RERUN).exists()).toBe(false);
  });

  it('shows cancel and rerun with push access', () => {
    permissions.value = { pull: true, push: true };

    expect(mountItem('running').find(CANCEL).exists()).toBe(true);
    expect(mountItem('success').find(RERUN).exists()).toBe(true);
  });
});

describe('pipeline row actions', () => {
  it('names the primary navigation and every action', () => {
    permissions.value = { push: true };
    const wrapper = mountItem('failure');
    expect(wrapper.find('.primary-link').attributes('aria-label')).toContain(
      '#3 Fix tenant routing, repo.pipeline.status.failure',
    );
    expect(wrapper.find('.primary-link').find('button').exists()).toBe(false);
    for (const button of wrapper.findAll('button')) expect(button.attributes('aria-label')).toBeTruthy();
  });

  it('requires confirmation before cancelling and leaves dismissals without a request', async () => {
    cancelPipeline.mockClear();
    permissions.value = { push: true };
    const wrapper = mountItem('running');
    await wrapper.find('[role="menuitem"][aria-label="list_rows.cancel_pipeline"]').trigger('select');
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true);
    expect(cancelPipeline).not.toHaveBeenCalled();
    await wrapper.find('[role="dialog"] button').trigger('click');
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false);
    expect(cancelPipeline).not.toHaveBeenCalled();
    await wrapper.find('[role="menuitem"][aria-label="list_rows.cancel_pipeline"]').trigger('select');
    await wrapper.findAll('[role="dialog"] button').at(-1)!.trigger('click');
    await flushPromises();
    expect(cancelPipeline).toHaveBeenCalledExactlyOnceWith(7, 3);
  });
});

describe('pipeline rerun progress', () => {
  it('allows one request at a time and shows an inline spinner', async () => {
    permissions.value = { push: true };
    let resolveRestart!: (value: { number: number }) => void;
    restartPipeline.mockImplementationOnce(
      async () =>
        new Promise((resolve) => {
          resolveRestart = resolve;
        }),
    );
    const wrapper = mountItem('failure');
    const button = wrapper.find('[role="menuitem"][aria-label="list_rows.rerun_pipeline"]');
    await button.trigger('select');
    await button.trigger('select');
    expect(restartPipeline).toHaveBeenCalledTimes(1);
    expect(button.attributes('disabled')).toBeDefined();
    expect(button.find('[data-icon="spinner"]').exists()).toBe(true);
    resolveRestart({ number: 4 });
    await flushPromises();
    expect(button.attributes('disabled')).toBeUndefined();
  });
});

describe('quick rerun', () => {
  const rerunButton = (wrapper: ReturnType<typeof mountItem>) => wrapper.find('[data-testid="pipeline-rerun"]');

  it('reruns a finished pipeline from the row and opens the new run', async () => {
    permissions.value = { push: true };
    restartPipeline.mockResolvedValueOnce({ number: 4 });
    const wrapper = mountItem('failure');
    await rerunButton(wrapper).trigger('click');
    await flushPromises();
    expect(restartPipeline).toHaveBeenCalledExactlyOnceWith(7, '3');
  });

  it.each(['running', 'pending', 'blocked'] as const)('offers no rerun on a %s pipeline', (status) => {
    permissions.value = { push: true };
    expect(rerunButton(mountItem(status)).exists()).toBe(false);
  });

  it('offers no rerun without push permission', () => {
    permissions.value = { push: false };
    expect(rerunButton(mountItem('failure')).exists()).toBe(false);
  });

  it('labels it on a failed row and leaves other finished rows to the menu', () => {
    permissions.value = { push: true };
    const failed = rerunButton(mountItem('failure'));
    expect(failed.classes()).not.toContain('row-action');
    expect(failed.text()).toBe('repo.pipeline.actions.restart');
    const passed = mountItem('success');
    expect(rerunButton(passed).exists()).toBe(false);
    expect(passed.find('[data-testid="pipeline-rerun-menu"]').exists()).toBe(true);
  });
});

describe('cancel from the list', () => {
  const cancel = (wrapper: ReturnType<typeof mountItem>) => wrapper.find('[data-testid="pipeline-cancel"]');

  it.each(['running', 'pending', 'started', 'preparing'])(
    'shows Cancel on a %s row and asks before cancelling',
    async (status) => {
      permissions.value = { push: true };
      cancelPipeline.mockClear();
      const wrapper = mountItem(status);
      expect(cancel(wrapper).text()).toBe('repo.pipeline.actions.cancel');
      expect(cancel(wrapper).classes()).not.toContain('row-action');

      await cancel(wrapper).trigger('click');
      expect(wrapper.find('[role="dialog"]').exists()).toBe(true);
      expect(cancelPipeline).not.toHaveBeenCalled();
    },
  );

  it('offers no row cancel without push permission or on a finished run', () => {
    permissions.value = { push: false };
    expect(cancel(mountItem('running')).exists()).toBe(false);
    permissions.value = { push: true };
    expect(cancel(mountItem('success')).exists()).toBe(false);
    expect(cancel(mountItem('failure')).exists()).toBe(false);
  });
});

describe('approval from the list', () => {
  const approve = (wrapper: ReturnType<typeof mountItem>) => wrapper.find('[data-testid="pipeline-approve"]');

  it('leads a waiting run to its approval panel instead of approving from the row', () => {
    permissions.value = { push: true };
    const link = approve(mountItem('blocked'));
    expect(link.exists()).toBe(true);
    expect(link.attributes('aria-label')).toBe('list_rows.review_approval');
  });

  it('offers no approval without push permission or on other states', () => {
    permissions.value = { push: false };
    expect(approve(mountItem('blocked')).exists()).toBe(false);
    permissions.value = { push: true };
    expect(approve(mountItem('failure')).exists()).toBe(false);
  });
});

describe('quick rerun outcome', () => {
  it('keeps the list open and offers the new run from the toast', async () => {
    permissions.value = { pull: true, push: true };
    push.mockClear();
    notify.mockClear();
    restartPipeline.mockResolvedValue({ number: 12 });

    await mountItem('failure').find('[data-testid="pipeline-rerun"]').trigger('click');
    await flushPromises();

    expect(push).not.toHaveBeenCalled();
    const toast = notify.mock.calls[0][0];
    expect(toast.type).toBe('success');

    toast.action.onClick();
    expect(push).toHaveBeenCalledWith({ name: 'repo-pipeline', params: { repoId: 7, pipelineId: 12 } });
  });
});

describe('pipeline timing', () => {
  it('marks the duration and says what the age counts from', () => {
    const wrapper = mountItem('success');
    expect(wrapper.find('.pipeline-duration [data-icon="duration"]').exists()).toBe(true);
    expect(wrapper.find('.pipeline-age').attributes('title')).toBe('repo.pipeline.created');
    expect(wrapper.find('.pipeline-commit').text()).toBe('abcdef1');
  });
});

describe('pipeline facts', () => {
  it('names the author and the event in words', () => {
    const wrapper = mountItem('success', { author: 'mira' });
    expect(wrapper.find('.pipeline-number').text()).toBe('#3');
    expect(wrapper.find('.pipeline-event').text()).toBe('repo.pipeline.event.push');
    expect(wrapper.find('.pipeline-author').text()).toContain('mira');
  });
});

describe('deploy runs', () => {
  it('marks the row and names the target environment', () => {
    const wrapper = mountItem('running', { event: WebhookEvents.Deploy, deploy_to: 'production' });
    expect(wrapper.find('[data-deploy]').exists()).toBe(true);
    expect(wrapper.find('.pipeline-event--deploy').exists()).toBe(true);
    expect(wrapper.find('[data-testid="pipeline-env"]').text()).toBe('production');
    expect(wrapper.find('.primary-link').attributes('aria-label')).toContain('list_rows.deploys_to');
  });

  it('falls back to the default environment when no target is set', () => {
    const wrapper = mountItem('success', { event: WebhookEvents.Deploy, deploy_to: '' });
    expect(wrapper.find('[data-testid="pipeline-env"]').text()).toBe('default');
  });

  it('leaves other runs plain', () => {
    const wrapper = mountItem('success');
    expect(wrapper.find('[data-deploy]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="pipeline-env"]').exists()).toBe(false);
  });
});

describe('pipeline row hierarchy', () => {
  it.each(['failure', 'error', 'blocked', 'pending', 'running', 'killed', 'declined', 'success'])(
    'spells out the %s state beside its icon',
    (status) => {
      const wrapper = mountItem(status);
      expect(wrapper.find('.pipeline-word').text()).toBe(`repo.pipeline.status.${status}`);
      expect(wrapper.find('.primary-link').attributes('aria-label')).toContain(`repo.pipeline.status.${status}`);
    },
  );

  it('exposes one cell per column, shifted by the selection column', async () => {
    const wrapper = mountItem('success');
    const columns = () => wrapper.findAll('[role="gridcell"]').map((cell) => cell.attributes('aria-colindex'));
    expect(wrapper.attributes('role')).toBe('row');
    expect(columns()).toEqual(['1', '2', '3', '4', '5', '6', '7', '8']);
    await wrapper.setProps({ showCheckbox: true });
    expect(columns()).toEqual(['1', '2', '3', '4', '5', '6', '7', '8', '9']);
  });

  it.each(['failure', 'success', 'pending'])('sets the %s title in one weight', (status) => {
    expect(mountItem(status).find('.primary-link').classes('font-medium')).toBe(true);
  });

  it('links the issue count once, whatever the width', () => {
    const wrapper = mountItem('failure', { errors: [{ is_warning: false }, { is_warning: true }] as never });
    expect(wrapper.findAll('.pipeline-issues')).toHaveLength(1);
    expect(wrapper.find('.pipeline-issues').attributes('aria-label')).toContain('repo.pipeline.error_count');
  });

  it('copies the number from the menu', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    const wrapper = mountItem('success');
    const item = wrapper.findAll('[role="menuitem"]').find((node) => node.find('[data-icon="ph:copy"]').exists())!;
    await item.trigger('select');
    expect(writeText).toHaveBeenCalledWith('#3');
    vi.unstubAllGlobals();
  });
});

describe('pipeline ref identity', () => {
  it('shows the PR branch alongside its event instead of another run number', () => {
    const wrapper = mountItem('failure', { event: WebhookEvents.PullRequest, branch: 'feat/tenant-isolation' });
    expect(wrapper.find('.pipeline-meta').text()).toContain('feat/tenant-isolation');
  });
});
