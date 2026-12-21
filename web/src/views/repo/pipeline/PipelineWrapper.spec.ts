import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick, ref } from 'vue';
import PipelineWrapper from './PipelineWrapper.vue';
import { WebhookEvents } from '~/lib/api/types';
import type { Pipeline } from '~/lib/api/types';

import { announce } from '~/lib/announce';
vi.mock('~/lib/announce', () => ({ announce: vi.fn() }));

const cancelPipeline = vi.fn();
const restartPipeline = vi.fn();
const routerPush = vi.fn();
const notify = vi.fn();
const pipeline = ref<Pipeline>();
const loadPipeline = vi.fn();
const summary = ref<{ line: string; explanation?: string }>();
const routeParams = ref<Record<string, string>>({});
const isPhone = ref(false);
const routeName = ref('repo-pipeline');
const event = ref('push');

vi.mock('@vueuse/core', async (original) => ({
  ...(await original<typeof import('@vueuse/core')>()),
  useMediaQuery: () => isPhone,
}));
vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ cancelPipeline, restartPipeline, getPipelineConfig: vi.fn().mockResolvedValue([]) }),
}));
vi.mock('~/compositions/useNotifications', () => ({ default: () => ({ notify }) }));
vi.mock('~/compositions/useAuthentication', () => ({ default: () => ({ isAuthenticated: true }) }));
vi.mock('~/lib/watchKey', () => ({
  watchKeyFor: () => (event.value === 'push' ? { event: 'push', target: 'main' } : null),
}));
vi.mock('~/compositions/useFavicon', () => ({ useFavicon: () => ({ updateStatus: vi.fn() }) }));
vi.mock('~/compositions/useForges', () => ({ useForges: () => ({ getForgeById: () => ({ type: 'forgejo' }) }) }));
vi.mock('~/compositions/useRouteBack', () => ({ useRouteBack: () => vi.fn() }));
vi.mock('~/compositions/usePipeline', () => ({
  default: () => ({
    duration: ref('1m'),
    created: ref('now'),
    message: ref('feat: add limiter'),
    shortMessage: ref('feat: add limiter'),
    prettyRef: ref('#520'),
  }),
}));
vi.mock('~/components/repo/pipeline/pipeline-status', async (importOriginal) => ({
  ...(await importOriginal<typeof import('~/components/repo/pipeline/pipeline-status')>()),
  useListPipeline: () => ({ relativeAge: ref('1m ago') }),
}));
vi.mock('~/components/repo/pipeline/useFailureLine', () => ({ useFailureLine: () => summary }));
vi.mock('~/store/pipelines', () => ({
  usePipelineStore: () => ({
    sseConnectionId: 0,
    getPipeline: () => pipeline,
    loadPipeline,
  }),
}));
vi.mock('vue-router', () => ({
  useRoute: () => ({ name: routeName.value, params: routeParams.value, query: {} }),
  useRouter: () => ({ push: routerPush }),
}));

const passSlots = {
  template: `<div>
    <slot name="breadcrumb" /><slot name="title" /><slot name="subtitle" /><slot name="headerActions" /><slot name="toolbar" />
    <slot name="tabActions" /><slot />
  </div>`,
};

const dialogStub = {
  props: ['open', 'pending'],
  emits: ['update:open', 'confirm'],
  template: `<div v-if="open" data-testid="dialog" :data-pending="pending">
    <button data-testid="keep" @click="$emit('update:open', false)" />
    <button data-testid="confirm" @click="$emit('confirm')" />
  </div>`,
};

function mountWrapper(status: Pipeline['status'], push = true, allowDeploy = false, workflows: unknown[] = []) {
  pipeline.value = { id: 1, number: 7, status, errors: [], workflows, commit: 'abcdef1234' } as unknown as Pipeline;
  return mount(PipelineWrapper, {
    shallow: true,
    props: { repoId: '1', pipelineId: '7' },
    global: {
      renderStubDefaultSlot: true,
      stubs: {
        Scaffold: passSlots,
        PageBreadcrumb: { template: '<div><slot /></div>' },
        Button: { template: '<button><slot /></button>' },
        PipelineCancelDialog: dialogStub,
        RouterLink: { template: '<a><slot /></a>' },
        DropdownMenu: { template: '<div><slot /></div>' },
        DropdownMenuTrigger: { template: '<div><slot /></div>' },
        DropdownMenuContent: { template: '<div><slot /></div>' },
        DropdownMenuItem: { template: '<div @click="$emit(\'select\')"><slot /></div>', emits: ['select'] },
        DropdownMenuLabel: { template: '<div><slot /></div>' },
        TooltipProvider: { template: '<div><slot /></div>' },
        Tooltip: { template: '<div><slot /></div>' },
        TooltipTrigger: { template: '<div><slot /></div>' },
        TooltipContent: { template: '<div><slot /></div>' },
      },
      provide: {
        repo: ref({
          id: 1,
          owner: 'acme',
          name: 'gateway',
          full_name: 'acme/gateway',
          forge_id: 1,
          forge_url: 'https://forge.example/acme/gateway',
          allow_deploy: allowDeploy,
        }),
        'repo-permissions': ref({ push, pull: true }),
        'repo-list-query': ref({}),
      },
      mocks: { $t: (key: string) => key },
    },
  });
}

describe('pipelineWrapper', () => {
  beforeEach(() => {
    loadPipeline.mockReset();
    loadPipeline.mockResolvedValue(undefined);
    isPhone.value = false;
    routeName.value = 'repo-pipeline';
    event.value = 'push';
    cancelPipeline.mockReset();
    cancelPipeline.mockResolvedValue(undefined);
    restartPipeline.mockReset();
    routerPush.mockReset();
    notify.mockReset();
    summary.value = undefined;
    routeParams.value = {};
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe('ref', () => {
    it('links a pull request ref to the pull request', async () => {
      const wrapper = mountWrapper('running');
      pipeline.value = {
        ...pipeline.value!,
        event: WebhookEvents.PullRequest,
        ref: 'refs/pull/520/head',
        branch: 'main',
      };
      await flushPromises();

      const link = wrapper.find('[data-testid="pipeline-ref"]');
      expect(link.element.tagName).toBe('A');
      expect(link.attributes('href')).toBe('https://forge.example/acme/gateway/pulls/520');
      expect(link.text()).toBe('#520');
      expect(link.attributes('title')).toBe('main');
    });

    it('keeps a branch ref as plain text', async () => {
      const wrapper = mountWrapper('running');
      pipeline.value = { ...pipeline.value!, event: WebhookEvents.Push, ref: 'refs/heads/main', branch: 'main' };
      await flushPromises();

      expect(wrapper.find('[data-testid="pipeline-ref"]').element.tagName).toBe('SPAN');
    });
  });

  describe('failure line', () => {
    const workflows = [
      {
        id: 1,
        state: 'failure',
        children: [
          { pid: 3, name: 'lint', state: 'success', exit_code: 0 },
          { pid: 4, name: 'unit-tests', state: 'failure', exit_code: 1 },
        ],
      },
    ];
    const line = (wrapper: ReturnType<typeof mountWrapper>) => wrapper.find('[data-testid="pipeline-failure-summary"]');

    it('stays out of the header while the failing log is open', () => {
      summary.value = { line: 'expected 429' };
      expect(line(mountWrapper('failure', true, false, workflows)).exists()).toBe(false);

      routeParams.value = { stepId: '4' };
      expect(line(mountWrapper('failure', true, false, workflows)).exists()).toBe(false);
    });

    it('points back to the failure from another step or tab', () => {
      summary.value = { line: 'expected 429' };
      routeParams.value = { stepId: '3' };
      expect(line(mountWrapper('failure', true, false, workflows)).text()).toContain('expected 429');

      routeParams.value = {};
      routeName.value = 'repo-pipeline-config';
      expect(line(mountWrapper('failure', true, false, workflows)).text()).toContain('expected 429');
    });
  });

  it('asks before cancelling from the header', async () => {
    const wrapper = mountWrapper('running');
    await flushPromises();

    await wrapper.find('[data-testid="pipeline-cancel"]').trigger('click');

    expect(wrapper.find('[data-testid="dialog"]').exists()).toBe(true);
    expect(cancelPipeline).not.toHaveBeenCalled();
  });

  it('leaves the run alone when kept running', async () => {
    const wrapper = mountWrapper('running');
    await flushPromises();
    await wrapper.find('[data-testid="pipeline-cancel"]').trigger('click');

    await wrapper.find('[data-testid="keep"]').trigger('click');

    expect(wrapper.find('[data-testid="dialog"]').exists()).toBe(false);
    expect(cancelPipeline).not.toHaveBeenCalled();
  });

  it('shows the request as pending, then closes once it went through', async () => {
    let finish!: () => void;
    cancelPipeline.mockReturnValue(new Promise<void>((resolve) => (finish = resolve)));
    const wrapper = mountWrapper('running');
    await flushPromises();
    await wrapper.find('[data-testid="pipeline-cancel"]').trigger('click');

    await wrapper.find('[data-testid="confirm"]').trigger('click');
    expect(cancelPipeline).toHaveBeenCalledWith(1, 7);
    expect(wrapper.find('[data-testid="dialog"]').attributes('data-pending')).toBe('true');

    finish();
    await flushPromises();
    expect(wrapper.find('[data-testid="dialog"]').exists()).toBe(false);
    expect(announce).toHaveBeenCalledTimes(1);
    expect(notify).not.toHaveBeenCalled();
  });

  it('keeps the question open when the request fails', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    cancelPipeline.mockRejectedValue(new Error('gone'));
    const wrapper = mountWrapper('running');
    await flushPromises();
    await wrapper.find('[data-testid="pipeline-cancel"]').trigger('click');

    await wrapper.find('[data-testid="confirm"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-testid="dialog"]').exists()).toBe(true);
    expect(notify).not.toHaveBeenCalled();
  });

  it('drops the question when the run ends on its own', async () => {
    const wrapper = mountWrapper('running');
    await flushPromises();
    await wrapper.find('[data-testid="pipeline-cancel"]').trigger('click');

    pipeline.value = { ...pipeline.value!, status: 'success' };
    await nextTick();
    await nextTick();

    expect(wrapper.find('[data-testid="dialog"]').exists()).toBe(false);
  });

  it('keeps the commit title and rerun in the compact header', async () => {
    isPhone.value = true;
    const wrapper = mountWrapper('failure');
    await flushPromises();

    const bar = wrapper.find('[data-testid="pipeline-identity"]');
    expect(bar.text()).toContain('feat: add limiter');
    expect(bar.find('[data-testid="pipeline-identity-restart"]').exists()).toBe(true);
    expect(bar.find('[data-testid="pipeline-identity-cancel"]').exists()).toBe(false);
  });

  it('asks before cancelling from the compact header too', async () => {
    isPhone.value = true;
    const wrapper = mountWrapper('running');
    await flushPromises();

    await wrapper.find('[data-testid="pipeline-identity-cancel"]').trigger('click');

    expect(wrapper.find('[data-testid="dialog"]').exists()).toBe(true);
  });

  it.each([
    [false, 'pipeline-restart', undefined],
    [true, 'pipeline-identity-restart', 'false'],
  ])('keeps route context and omits actions when the first read fails (phone: %s)', async (phone, id, enabled) => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    isPhone.value = phone;
    const healthy = mountWrapper('failure');
    await flushPromises();
    expect(healthy.find(`[data-testid="${id}"]`).attributes('disabled') ?? undefined).toBe(enabled ?? undefined);

    loadPipeline.mockRejectedValue(new Error('offline'));
    const failed = mountWrapper('failure');
    await flushPromises();
    expect(failed.find(`[data-testid="${id}"]`).exists()).toBe(false);
    expect(failed.text()).toContain('repo.pipeline.pipeline');
    expect(failed.find('error-state-stub').attributes('title')).toBe('page_state.pipeline_load_failed');
    expect(failed.findAll('tab-stub').length).toBeGreaterThan(0);
  });

  it('offers no actions to someone who cannot push', async () => {
    const wrapper = mountWrapper('running', false);
    await flushPromises();

    expect(wrapper.find('[data-testid="pipeline-cancel"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="pipeline-identity-restart"]').exists()).toBe(false);
  });

  const actionOrder = (wrapper: ReturnType<typeof mountWrapper>) =>
    wrapper
      .find('[data-testid="pipeline-actions"]')
      .findAll(
        'watch-popover-stub, [data-testid="pipeline-restart"]:not(div), [data-testid="pipeline-cancel"], [data-testid="pipeline-deploy"], [data-testid="pipeline-more-actions"]',
      )
      .map((node) => (node.attributes('data-testid') ?? 'watch').replace('pipeline-', ''));

  it.each<[Pipeline['status'], string[]]>([
    ['running', ['watch', 'cancel', 'more-actions']],
    ['pending', ['watch', 'cancel', 'more-actions']],
    ['failure', ['watch', 'restart']],
    ['success', ['watch', 'restart', 'deploy']],
  ])('keeps the header actions in their slots on a %s pipeline', async (status, expected) => {
    const wrapper = mountWrapper(status, true, true);
    await flushPromises();

    expect(actionOrder(wrapper)).toEqual(expected);
  });

  it('keeps the rerun of a running pipeline in the overflow menu', async () => {
    const wrapper = mountWrapper('running');
    await flushPromises();

    expect(wrapper.find('[data-testid="pipeline-restart"]').element.tagName).toBe('DIV');
  });

  it('leaves nothing but a watch to someone who cannot push', async () => {
    const wrapper = mountWrapper('failure', false);
    await flushPromises();

    expect(actionOrder(wrapper)).toEqual(['watch']);
  });

  it('offers no watch where the event cannot be watched', async () => {
    event.value = 'pull_request';
    const wrapper = mountWrapper('failure');
    await flushPromises();

    expect(actionOrder(wrapper)).toEqual(['restart']);
  });

  it('marks rerun as pending in place and goes to the new pipeline', async () => {
    let finish!: (value: { number: number }) => void;
    restartPipeline.mockReturnValue(new Promise((resolve) => (finish = resolve)));
    const wrapper = mountWrapper('failure');
    await flushPromises();

    await wrapper.find('[data-testid="pipeline-restart"]').trigger('click');
    expect(wrapper.find('[data-testid="pipeline-restart"]').attributes('aria-busy')).toBe('true');
    expect(wrapper.find('[data-testid="pipeline-restart"]').attributes('disabled')).toBeDefined();

    finish({ number: 8 });
    await flushPromises();

    expect(routerPush).toHaveBeenCalledWith({ name: 'repo-pipeline', params: { pipelineId: 8 } });
  });

  it('leaves the reader where they went when a rerun finishes after they moved on', async () => {
    let finish!: (value: { number: number }) => void;
    restartPipeline.mockReturnValue(new Promise((resolve) => (finish = resolve)));
    const wrapper = mountWrapper('failure');
    await flushPromises();
    await wrapper.find('[data-testid="pipeline-restart"]').trigger('click');

    wrapper.unmount();
    finish({ number: 8 });
    await flushPromises();

    expect(routerPush).not.toHaveBeenCalled();
    expect(notify).toHaveBeenCalled();
  });

  it('offers every pipeline section from the compact header', async () => {
    isPhone.value = true;
    const wrapper = mountWrapper('failure');
    await flushPromises();

    const menu = wrapper.find('[data-testid="pipeline-identity-sections-menu"]').text();
    for (const key of ['repo.pipeline.tasks', 'repo.pipeline.config', 'repo.pipeline.graph.title']) {
      expect(menu).toContain(key);
    }
  });

  it.each([
    ['repo-pipeline', 'repo.pipeline.tasks'],
    ['repo-pipeline-config', 'repo.pipeline.config'],
    ['repo-pipeline-graph', 'repo.pipeline.graph.title'],
    ['repo-pipeline-metadata', 'repo.pipeline.metadata.title'],
  ])('names the current tab on the section button of %s', async (name, label) => {
    isPhone.value = true;
    routeName.value = name;
    const wrapper = mountWrapper('failure');
    await flushPromises();

    expect(wrapper.find('[data-testid="pipeline-identity-sections"]').attributes('label')).toBe(label);
  });

  it('uses the compact header only on a phone', async () => {
    const wrapper = mountWrapper('failure');
    await flushPromises();

    expect(wrapper.find('[data-testid="pipeline-identity"]').exists()).toBe(false);
  });

  it('keeps watch and deploy reachable from the compact header', async () => {
    isPhone.value = true;
    const wrapper = mountWrapper('success', true, true);
    await flushPromises();

    const bar = wrapper.find('[data-testid="pipeline-identity"]');
    expect(bar.find('watch-popover-stub').exists()).toBe(true);
    expect(bar.find('[data-testid="pipeline-identity-deploy"]').exists()).toBe(true);
  });

  it('keeps rerun reachable from the compact header of a running pipeline', async () => {
    isPhone.value = true;
    const wrapper = mountWrapper('running');
    await flushPromises();

    const menu = wrapper.find('[data-testid="pipeline-identity-sections-menu"]');
    expect(menu.find('[data-testid="pipeline-identity-restart"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="pipeline-identity-cancel"]').exists()).toBe(true);
  });
});
