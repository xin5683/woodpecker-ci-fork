import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils';
import { TooltipProvider } from 'reka-ui';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { computed, h, nextTick, reactive, ref } from 'vue';
import { createI18n } from 'vue-i18n';

import AppSidebar from './AppSidebar.vue';

const route = reactive({ name: 'repos', path: '/repos', fullPath: '/repos' });
const open = ref(true);
const sidebar = {
  open,
  isMobile: ref(false),
  isNarrow: ref(false),
  openMobile: ref(false),
  state: computed(() => (open.value ? 'expanded' : 'collapsed')),
  setOpen: vi.fn((value: boolean) => {
    open.value = value;
  }),
  setOpenMobile: vi.fn(),
  toggleSidebar: vi.fn(),
};

vi.mock('vue-router', () => ({ useRoute: () => route }));
vi.mock('~/components/ui/sidebar/utils', () => ({ useSidebar: () => sidebar }));
const user = ref<{ login: string } | undefined>({ login: 'crow' });
vi.mock('~/compositions/useAuthentication', () => ({ default: () => ({ user }) }));
vi.mock('~/compositions/useCommandPalette', () => ({ useCommandPalette: () => ({ toggle: vi.fn() }) }));
vi.mock('~/compositions/useConfig', () => ({ default: () => ({ rootPath: '', version: '1.0.0' }) }));
vi.mock('~/compositions/useVersion', () => ({ useVersion: () => ref(undefined) }));
vi.mock('~/compositions/usePermissions', () => ({
  default: () => ({ canAny: () => true, canSee: () => true }),
  adminAreaPermissions: [],
}));

function mountSidebar() {
  const i18n = createI18n({ legacy: false, locale: 'en', missing: (_locale, key) => key, missingWarn: false });
  return mount(
    { render: () => h(TooltipProvider, () => h(AppSidebar)) },
    {
      attachTo: document.body,
      global: {
        plugins: [i18n],
        stubs: {
          RouterLink: RouterLinkStub,
          Teleport: true,
          QueueSummary: true,
          UserMenu: true,
          WatchBell: true,
          ForgeAuthStatus: true,
        },
      },
    },
  );
}

function trigger(wrapper: ReturnType<typeof mountSidebar>, label: string) {
  const button = wrapper.findAll('button').find((candidate) => candidate.text() === label);
  if (!button) throw new Error(`no fold button labelled ${label}`);
  return button;
}

const linkTargets = (wrapper: ReturnType<typeof mountSidebar>) =>
  wrapper.findAllComponents(RouterLinkStub).map((link) => (link.props('to') as { name: string }).name);

const scrollIntoView = vi.fn();

describe('app sidebar folding', () => {
  beforeEach(() => {
    localStorage.clear();
    Object.assign(route, { name: 'repos', path: '/repos', fullPath: '/repos' });
    open.value = true;
    sidebar.isMobile.value = false;
    user.value = { login: 'crow' };
    sidebar.isNarrow.value = false;
    sidebar.setOpen.mockClear();
    sidebar.setOpenMobile.mockClear();
    Element.prototype.scrollIntoView = scrollIntoView;
    scrollIntoView.mockClear();
  });

  it('folds every group and remembers it', async () => {
    const wrapper = mountSidebar();
    expect(linkTargets(wrapper)).toContain('user-secrets');
    expect(linkTargets(wrapper)).not.toContain('admin-settings-queue');

    await trigger(wrapper, 'nav_credentials').trigger('click');
    await trigger(wrapper, 'admin.settings.sidebar_title').trigger('click');
    await flushPromises();

    expect(linkTargets(wrapper)).toContain('admin-settings-queue');
    expect(JSON.parse(localStorage.getItem('crow:sidebar-closed-groups') ?? '[]')).toEqual(['credentials']);
    wrapper.unmount();
  });

  it('opens the group of the current page but lets the user fold it again', async () => {
    localStorage.setItem('crow:sidebar-closed-groups', JSON.stringify(['admin']));
    route.name = 'admin-settings-queue';
    const wrapper = mountSidebar();
    await flushPromises();
    expect(trigger(wrapper, 'admin.settings.sidebar_title').attributes('aria-expanded')).toBe('true');
    expect(wrapper.find('[data-testid="folded-active-marker"]').exists()).toBe(false);

    await trigger(wrapper, 'admin.settings.sidebar_title').trigger('click');
    await flushPromises();
    expect(trigger(wrapper, 'admin.settings.sidebar_title').attributes('aria-expanded')).toBe('false');
    expect(wrapper.find('[data-testid="folded-active-marker"]').exists()).toBe(true);
    wrapper.unmount();
  });

  it('keeps every icon on the rail, whatever is folded', async () => {
    localStorage.setItem('crow:sidebar-closed-groups', JSON.stringify(['credentials', 'general', 'admin']));
    open.value = false;
    const wrapper = mountSidebar();
    await flushPromises();
    expect(linkTargets(wrapper)).toEqual(expect.arrayContaining(['repos', 'user-secrets', 'user-metrics']));
    expect(linkTargets(wrapper)).not.toContain('admin-settings-queue');
    const foldButtons = wrapper.findAll('[data-sidebar="group-label"]');
    expect(foldButtons).toHaveLength(3);
    expect(foldButtons.every((button) => button.attributes('disabled') !== undefined)).toBe(true);
    wrapper.unmount();
  });

  it('offers the collapse button in both states, so the rail can be expanded again', async () => {
    const wrapper = mountSidebar();
    const toggle = () => wrapper.find('[data-sidebar="trigger"]');
    expect(toggle().attributes('aria-label')).toBe('collapse_sidebar');
    expect(toggle().attributes('aria-expanded')).toBe('true');
    open.value = false;
    await nextTick();
    expect(toggle().exists()).toBe(true);
    expect(toggle().classes()).not.toContain('group-data-[collapsible=icon]:hidden');
    expect(toggle().attributes('aria-label')).toBe('expand_sidebar');
    expect(toggle().attributes('aria-expanded')).toBe('false');
    await toggle().trigger('click');
    expect(sidebar.toggleSidebar).toHaveBeenCalled();
    wrapper.unmount();
  });

  it('returns a rail expanded on a narrow viewport to icons after navigating', async () => {
    sidebar.isNarrow.value = true;
    const wrapper = mountSidebar();
    route.path = '/agents';
    await nextTick();
    expect(sidebar.setOpen).toHaveBeenCalledWith(false);
    wrapper.unmount();
  });

  it('leaves the stored choice alone on wide viewports', async () => {
    const wrapper = mountSidebar();
    route.path = '/agents';
    await nextTick();
    expect(sidebar.setOpen).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it('scrolls the active item into view on load and after navigating', async () => {
    route.name = 'admin-settings-queue';
    const wrapper = mountSidebar();
    await flushPromises();
    expect(scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' });
    expect((scrollIntoView.mock.contexts.at(-1) as Element).textContent).toContain('admin.settings.queue.queue');

    scrollIntoView.mockClear();
    route.name = 'admin-settings-caches';
    await flushPromises();
    expect(scrollIntoView).toHaveBeenCalled();
    wrapper.unmount();
  });

  it('reveals the active item when the mobile sheet opens', async () => {
    const wrapper = mountSidebar();
    await flushPromises();
    scrollIntoView.mockClear();

    sidebar.openMobile.value = true;
    await flushPromises();
    expect(scrollIntoView).toHaveBeenCalled();
    sidebar.openMobile.value = false;
    wrapper.unmount();
  });

  it('leaves logging out to the user menu and keeps the docs in the footer', async () => {
    const wrapper = mountSidebar();
    await flushPromises();
    const footerLinks = wrapper.findAll('[data-sidebar="footer"] a').map((link) => link.attributes('href'));
    expect(footerLinks).toContain('https://docs.crowci.com/');
    expect(footerLinks.some((href) => href?.includes('/logout'))).toBe(false);
    wrapper.unmount();
  });

  it('offers the login in the footer when nobody is signed in', () => {
    user.value = undefined;
    const wrapper = mountSidebar();
    const menus = wrapper.findAll('user-menu-stub');
    expect(menus).toHaveLength(1);
    expect(menus[0].attributes('variant')).toBe('row');
    expect(wrapper.find('queue-summary-stub').exists()).toBe(false);
    expect(wrapper.find('watch-bell-stub').exists()).toBe(false);
    wrapper.unmount();
  });
});
