import { flushPromises, mount } from '@vue/test-utils';
import type { VueWrapper } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { computed, defineComponent, h, ref } from 'vue';
import { createMemoryHistory, createRouter, RouterView } from 'vue-router';

import type { Repo } from '~/lib/api/types';

import General from './General.vue';

const updateRepo = vi.fn();
const loadRepo = vi.fn();
const admin = ref(true);

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ updateRepo }),
}));

vi.mock('~/compositions/useAuthentication', () => ({
  default: () => ({ user: computed(() => ({ admin: admin.value })) }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify: vi.fn() }),
}));

vi.mock('~/compositions/useCrowTitle', () => ({
  useCrowTitle: vi.fn(),
}));

vi.mock('~/store/repos', () => ({
  useRepoStore: () => ({ loadRepo }),
}));

vi.mock('vue-i18n', async (original) => ({
  ...(await original<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key }),
}));

const storedRepo = {
  id: 7,
  full_name: 'acme/gateway',
  config_file: '.crow/',
  timeout: 60,
  visibility: 'public',
  require_approval: 'forks',
  trusted: { network: true, volumes: false, security: false },
  allow_pr: true,
  allow_deploy: true,
  allow_manual: true,
  skipped_pr_status: true,
  deploy_team: 'release',
  cancel_previous_pipeline_events: ['push'],
  // Spelled in a way the form would rewrite to 720h, so an edit elsewhere must not touch it.
  logs_keep_duration: '720h0m0s',
  logs_keep_min: 5,
  netrc_trusted: ['codefloe.com/acme/clone'],
} as unknown as Repo;

let mounted: VueWrapper | undefined;

async function mountGeneral(path = '/repos/7/settings', repo: Repo = storedRepo) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/repos/:repoId/settings', name: 'repo-settings', component: General },
      { path: '/elsewhere', name: 'elsewhere', component: { template: '<p>elsewhere</p>' } },
    ],
  });
  await router.push(path);
  await router.isReady();
  const wrapper = mount(defineComponent({ render: () => h(RouterView) }), {
    attachTo: document.body,
    global: {
      plugins: [router],
      mocks: { $t: (key: string) => key },
      provide: { repo: computed(() => repo) },
      stubs: {
        ActionsButtons: { template: '<div data-testid="actions-buttons"><button>repair</button></div>' },
        'i18n-t': { template: '<span><slot /></span>' },
        DiscardChangesDialog: {
          props: ['open'],
          template: '<div v-if="open" data-testid="discard-dialog" />',
        },
      },
    },
  });
  mounted = wrapper;
  await flushPromises();
  return { wrapper, router };
}

type Wrapper = Awaited<ReturnType<typeof mountGeneral>>['wrapper'];

function tab(wrapper: Wrapper, label: string) {
  return wrapper.findAll('[data-testid="settings-section-nav"] a').find((t) => t.text().startsWith(label))!;
}

async function openSection(wrapper: Wrapper, label: string) {
  await tab(wrapper, label).trigger('click');
  await flushPromises();
}

async function setInput(wrapper: Wrapper, placeholder: string, value: string) {
  await wrapper.find(`input[placeholder="${placeholder}"]`).setValue(value);
  await flushPromises();
}

// vee-validate debounces schema validation by a few milliseconds, past what flushPromises waits for.
async function settle() {
  await new Promise((resolve) => setTimeout(resolve, 20));
  await flushPromises();
}

async function submit(wrapper: Wrapper) {
  await wrapper.find('form').trigger('submit');
  await settle();
}

const execution = 'repo.settings.general.section_execution';
const privileges = 'repo.settings.general.section_privileges';
const retention = 'repo.settings.general.purge_logs.title';
const triggers = 'repo.settings.general.section_triggers';

describe('repository general settings', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
    admin.value = true;
    updateRepo.mockResolvedValue({});
  });

  afterEach(() => {
    mounted?.unmount();
    document.body.innerHTML = '';
  });

  it('shows every section on one page, with a list of them beside it', async () => {
    const { wrapper } = await mountGeneral();

    expect(wrapper.find('[data-testid="settings-section-nav"]').attributes('aria-label')).toBe(
      'repo.settings.general.general',
    );
    const labels = [
      triggers,
      execution,
      'repo.settings.general.section_access',
      privileges,
      retention,
      'repo.settings.actions.section',
    ];
    expect(wrapper.findAll('[data-testid="settings-section-nav"] a').map((t) => t.text())).toEqual(labels);
    const sections = wrapper.findAll('[data-settings-section]');
    expect(sections.map((section) => section.find('h1, h2, h3, h4').text())).toEqual(labels);
    expect(sections.every((section) => section.attributes('hidden') === undefined)).toBe(true);
    expect(wrapper.find('[data-testid="actions-buttons"]').exists()).toBe(true);
    expect(tab(wrapper, triggers).attributes('aria-current')).toBe('location');
  });

  it('turns each on/off setting into a switch beside its label', async () => {
    const { wrapper } = await mountGeneral();

    const triggersSection = wrapper.find('[data-settings-section="triggers"]');
    expect(triggersSection.findAll('[role="switch"]')).toHaveLength(4);
    expect(triggersSection.find('[role="checkbox"]').exists()).toBe(false);
  });

  describe('saving', () => {
    it('sends every section, stored retention verbatim, after an edit in one section', async () => {
      const { wrapper } = await mountGeneral('/repos/7/settings?section=execution');

      await setInput(wrapper, 'repo.settings.general.pipeline_path.default_short', 'ci/');
      await openSection(wrapper, 'repo.settings.actions.section');
      await openSection(wrapper, triggers);
      await submit(wrapper);

      expect(updateRepo).toHaveBeenCalledExactlyOnceWith(
        7,
        {
          config_file: 'ci/',
          timeout: 60,
          visibility: 'public',
          require_approval: 'forks',
          trusted: { network: true, volumes: false, security: false },
          allow_pr: true,
          allow_deploy: true,
          allow_manual: true,
          skipped_pr_status: true,
          deploy_team: 'release',
          cancel_previous_pipeline_events: ['push'],
          logs_keep_duration: '720h0m0s',
          logs_keep_min: 5,
          netrc_trusted: ['codefloe.com/acme/clone'],
        },
        { silent: true },
      );
    });

    it('keeps stored values that no field shows when the user is not an admin', async () => {
      admin.value = false;
      const { wrapper } = await mountGeneral();

      await wrapper.find('input[type="text"], input:not([type])').setValue('team');
      await flushPromises();
      await submit(wrapper);

      expect(updateRepo.mock.calls[0][1].trusted).toEqual(storedRepo.trusted);
    });

    it('adds a typed image from the privileges section when saving from another', async () => {
      const { wrapper } = await mountGeneral('/repos/7/settings?section=privileges');

      await wrapper.find('input[aria-label="add"]').setValue('codefloe.com/acme/other');
      await openSection(wrapper, retention);
      await submit(wrapper);

      expect(updateRepo.mock.calls[0][1].netrc_trusted).toEqual(['codefloe.com/acme/clone', 'codefloe.com/acme/other']);
    });
  });

  describe('id token issuer', () => {
    it('shows the issuer when the server issues ID tokens', async () => {
      const issuer = 'https://ci.example.com/oidc/1';
      const { wrapper } = await mountGeneral('/repos/7/settings?section=privileges', {
        ...storedRepo,
        id_token_issuer: issuer,
      });

      expect(wrapper.find('[data-testid="id-token-issuer"]').text()).toBe(issuer);
    });

    it('hides it otherwise', async () => {
      const { wrapper } = await mountGeneral('/repos/7/settings?section=privileges');

      expect(wrapper.find('[data-testid="id-token-issuer"]').exists()).toBe(false);
    });
  });

  describe('conditional fields', () => {
    it('shows the team field only while deployments are allowed, and still saves after hiding it', async () => {
      const { wrapper } = await mountGeneral();
      const team = 'input[placeholder="repo.settings.general.deploy_team.placeholder"]';
      const deploy = wrapper.findAll('[data-settings-section="triggers"] [role="switch"]')[3];
      expect(wrapper.find(team).exists()).toBe(true);

      await deploy.trigger('click');
      await flushPromises();
      expect(wrapper.find(team).exists()).toBe(false);

      await submit(wrapper);
      expect(updateRepo.mock.calls[0][1]).toMatchObject({ allow_deploy: false, deploy_team: 'release' });
    });

    it('shows the skipped pull request status only while pull requests are allowed, and still saves after hiding it', async () => {
      const { wrapper } = await mountGeneral();
      const skipped = 'repo.settings.general.skipped_pr_status.allow';
      const pulls = wrapper.findAll('[data-settings-section="triggers"] [role="switch"]')[0];
      expect(wrapper.text()).toContain(skipped);

      await pulls.trigger('click');
      await flushPromises();
      expect(wrapper.text()).not.toContain(skipped);

      await submit(wrapper);
      expect(updateRepo.mock.calls[0][1]).toMatchObject({ allow_pr: false, skipped_pr_status: true });
    });

    it('saves after retention moves away from an age limit, which unmounts the unit select', async () => {
      const { wrapper } = await mountGeneral('/repos/7/settings?section=retention');

      await wrapper
        .findAll('[role="radio"]')
        .find((r) => r.attributes('value') === 'count')!
        .trigger('click');
      await flushPromises();
      await submit(wrapper);

      expect(updateRepo.mock.calls[0][1]).toMatchObject({ logs_keep_duration: '', logs_keep_min: 5 });
    });
  });

  describe('invalid fields', () => {
    const noMinimum = { ...storedRepo, logs_keep_duration: '48h', logs_keep_min: 0 };

    async function failRetention() {
      const result = await mountGeneral('/repos/7/settings', noMinimum);
      const { wrapper, router } = result;
      await openSection(wrapper, retention);
      await wrapper
        .findAll('[role="radio"]')
        .find((r) => r.attributes('value') === 'age_and_count')!
        .trigger('click');
      await flushPromises();
      // Filled in by the mode switch, cleared so the required-value rule fails.
      const count = wrapper.find<HTMLInputElement>(`input[placeholder="90"]`);
      await count.setValue('');
      await count.trigger('blur');
      await flushPromises();
      await router.replace({ query: {} });
      await settle();
      return result;
    }

    it('moves to the section with the invalid field, focuses it and marks the section', async () => {
      const { wrapper, router } = await failRetention();
      expect(tab(wrapper, triggers).attributes('aria-current')).toBe('location');

      await submit(wrapper);
      await vi.waitFor(() => expect(router.currentRoute.value.query.section).toBe('retention'));
      await flushPromises();

      expect(updateRepo).not.toHaveBeenCalled();
      expect(tab(wrapper, retention).find('[data-testid="section-invalid"]').exists()).toBe(true);
      expect(tab(wrapper, triggers).find('[data-testid="section-invalid"]').exists()).toBe(false);
      const focused = document.activeElement as HTMLInputElement;
      expect(focused.placeholder).toBe('90');
    });
  });

  it.each([
    ['age', 'input[placeholder="30"]', { logs_keep_duration: '48h', logs_keep_min: 0 }],
    ['count', 'input[type="number"], input[inputmode]', { logs_keep_duration: '', logs_keep_min: 7 }],
  ])('keeps the stored %s when retention leaves that mode and comes back', async (mode, selector, stored) => {
    const { wrapper } = await mountGeneral('/repos/7/settings?section=retention', { ...storedRepo, ...stored });
    const panel = () => wrapper.find('[data-settings-section="retention"]');
    const pick = async (value: string) => {
      await wrapper
        .findAll('[role="radio"]')
        .find((r) => r.attributes('value') === value)!
        .trigger('click');
      await settle();
    };
    const shown = () => panel().find<HTMLInputElement>(selector).element.value;
    const before = shown();

    await pick('forever');
    await pick(mode);

    expect(shown()).toBe(before);
    expect(wrapper.find('form button[type="submit"]').exists()).toBe(false);
  });

  it('drops the error marker when the invalid field goes away with its retention mode', async () => {
    const { wrapper } = await mountGeneral('/repos/7/settings?section=retention', {
      ...storedRepo,
      logs_keep_duration: '48h',
      logs_keep_min: 0,
    });
    const age = wrapper.find<HTMLInputElement>('input[placeholder="30"]');
    await age.setValue('');
    await age.trigger('blur');
    await settle();
    expect(tab(wrapper, retention).find('[data-testid="section-invalid"]').exists()).toBe(true);

    await wrapper
      .findAll('[role="radio"]')
      .find((r) => r.attributes('value') === 'forever')!
      .trigger('click');
    await settle();
    expect(tab(wrapper, retention).find('[data-testid="section-invalid"]').exists()).toBe(false);

    await submit(wrapper);
    expect(updateRepo).toHaveBeenCalledOnce();
  });

  describe('dirty state', () => {
    it('marks only the section with unsaved changes and keeps the save bar while moving between sections', async () => {
      const { wrapper } = await mountGeneral('/repos/7/settings?section=execution');
      expect(wrapper.find('[data-testid="section-dirty"]').exists()).toBe(false);
      expect(wrapper.find('[data-testid="unsaved-changes"]').exists()).toBe(false);

      await setInput(wrapper, 'repo.settings.general.pipeline_path.default_short', 'ci/');
      expect(tab(wrapper, execution).find('[data-testid="section-dirty"]').exists()).toBe(true);
      expect(wrapper.findAll('[data-testid="section-dirty"]')).toHaveLength(1);

      await openSection(wrapper, retention);
      expect(wrapper.find('[data-testid="unsaved-changes"]').exists()).toBe(true);
      expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined();
    });

    it('counts a typed image as a change to the privileges section', async () => {
      const { wrapper } = await mountGeneral('/repos/7/settings?section=privileges');

      await wrapper.find('input[aria-label="add"]').setValue('codefloe.com/acme/other');

      expect(tab(wrapper, privileges).find('[data-testid="section-dirty"]').exists()).toBe(true);
    });

    it('shows no save bar until something changes', async () => {
      const { wrapper } = await mountGeneral('/repos/7/settings');

      expect(wrapper.find('button[type="submit"]').exists()).toBe(false);
    });
  });

  describe('deep links', () => {
    it('opens the section named in the URL', async () => {
      const { wrapper } = await mountGeneral('/repos/7/settings?section=retention');

      expect(tab(wrapper, retention).attributes('aria-current')).toBe('location');
    });

    it('falls back to the first section for an unknown value', async () => {
      const { wrapper } = await mountGeneral('/repos/7/settings?section=nope');

      expect(tab(wrapper, triggers).attributes('aria-current')).toBe('location');
    });

    it('writes the open section to the URL without adding history', async () => {
      const { wrapper, router } = await mountGeneral();
      const replace = vi.spyOn(router, 'replace');
      const push = vi.spyOn(router, 'push');

      await openSection(wrapper, execution);
      expect(router.currentRoute.value.fullPath).toBe('/repos/7/settings?section=execution');

      await openSection(wrapper, triggers);
      expect(router.currentRoute.value.fullPath).toBe('/repos/7/settings');
      expect(replace).toHaveBeenCalledTimes(2);
      expect(push).not.toHaveBeenCalled();
    });

    it('does not ask about unsaved changes when moving between sections, only when leaving', async () => {
      const { wrapper, router } = await mountGeneral('/repos/7/settings?section=execution');
      await setInput(wrapper, 'repo.settings.general.pipeline_path.default_short', 'ci/');

      await openSection(wrapper, retention);
      expect(router.currentRoute.value.query.section).toBe('retention');
      expect(wrapper.find('[data-testid="discard-dialog"]').exists()).toBe(false);

      await router.push('/elsewhere');
      await flushPromises();
      expect(wrapper.find('[data-testid="discard-dialog"]').exists()).toBe(true);
      expect(router.currentRoute.value.path).toBe('/repos/7/settings');
    });
  });
});
