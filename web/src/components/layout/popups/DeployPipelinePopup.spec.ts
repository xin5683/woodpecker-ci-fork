import { flushPromises, mount } from '@vue/test-utils';
import type { DeployOptions } from '~/lib/api/types';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';
import DeployPipelinePopup from './DeployPipelinePopup.vue';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
}));

vi.mock('~/compositions/useTheme', () => ({
  useTheme: () => ({
    theme: ref('light'),
    storeTheme: ref('auto'),
    themeName: ref('crow-ci'),
    currentTheme: ref({ id: 'crow-ci', name: 'Crow CI', light: {}, dark: {} }),
    availableThemes: ref([]),
  }),
}));

const getPipelineDeployOptions = vi.fn();
const deployPipeline = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getPipelineDeployOptions, deployPipeline }),
}));

vi.mock('~/compositions/useLoadingOverlay', () => ({
  useLoadingOverlay: () => ({ withOverlay: async (_: string, fn: () => Promise<unknown>) => fn() }),
}));

vi.mock('~/compositions/useInjectProvide', () => ({
  requiredInject: () => ref({ id: 1 }),
}));

const declared: DeployOptions = {
  environments: ['production', 'staging'],
  any_environment: false,
  tasks: ['migrate'],
  workflows: [],
};

function respond(target: { environment?: string; task?: string }): DeployOptions {
  if (target.environment === 'staging') {
    return {
      ...declared,
      workflows: [
        { name: 'deploy', variables: [{ name: 'version', required: true, default: 'v1' }] },
        { name: 'release', approval: { users: ['alice'] } },
      ],
    };
  }
  return declared;
}

function mountPopup() {
  return mount(DeployPipelinePopup, {
    props: { open: true, pipelineNumber: '5' },
    global: { stubs: { DialogPortal: { template: '<div><slot /></div>' } } },
  });
}

function button(wrapper: ReturnType<typeof mountPopup>, text: string) {
  const found = wrapper.findAll('button').find((b) => b.text() === text);
  if (!found) throw new Error(`no button ${text}`);
  return found;
}

describe('deployPipelinePopup', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    getPipelineDeployOptions.mockImplementation(async (_repo: number, _pl: string, target: object) =>
      Promise.resolve(respond(target)),
    );
    deployPipeline.mockResolvedValue({ number: 6 });
  });

  it('offers the environments the config declares, without free text', async () => {
    const wrapper = mountPopup();
    await flushPromises();

    expect(button(wrapper, 'production').exists()).toBe(true);
    expect(button(wrapper, 'staging').exists()).toBe(true);
    expect(wrapper.findAll('button').some((b) => b.text() === 'repo.deploy_pipeline.environment.custom')).toBe(false);
  });

  it('shows the running workflows and deploys with their declared variables', async () => {
    const wrapper = mountPopup();
    await flushPromises();

    await button(wrapper, 'staging').trigger('click');
    await flushPromises();

    expect(getPipelineDeployOptions).toHaveBeenLastCalledWith(
      1,
      '5',
      { environment: 'staging', task: '' },
      { silent: false },
    );
    expect(wrapper.text()).toContain('deploy');
    const approvals = wrapper.findAll('[data-testid="deploy-approval"]');
    expect(approvals).toHaveLength(1);
    expect(approvals[0].text()).toBe('repo.deploy_pipeline.approval.by');

    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(deployPipeline).toHaveBeenCalledWith(1, '5', {
      id: '',
      environment: 'staging',
      task: '',
      variables: { version: 'v1' },
    });
  });

  it('blocks a deploy no workflow runs for', async () => {
    const wrapper = mountPopup();
    await flushPromises();

    await button(wrapper, 'production').trigger('click');
    await flushPromises();

    expect(wrapper.text()).toContain('repo.deploy_pipeline.workflows.empty');
    expect(button(wrapper, 'repo.deploy_pipeline.trigger').attributes('disabled')).toBeDefined();
  });

  it('asks for a target when the config names none', async () => {
    getPipelineDeployOptions.mockResolvedValue({
      environments: [],
      any_environment: true,
      tasks: [],
      workflows: [{ name: 'build' }],
    });
    const wrapper = mountPopup();
    await flushPromises();

    expect(wrapper.text()).toContain('repo.deploy_pipeline.environment.none_declared');
    expect(wrapper.find('input[placeholder="repo.deploy_pipeline.environment.custom_placeholder"]').exists()).toBe(
      true,
    );
  });
});
