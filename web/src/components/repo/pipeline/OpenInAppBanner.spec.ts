import { mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';

import OpenInAppBanner from './OpenInAppBanner.vue';

const config = vi.hoisted((): { appLinkBase: string; user: { id: number } | null } => ({
  appLinkBase: 'https://crowci.com/o/',
  user: { id: 1 },
}));
const ios = vi.hoisted(() => ({ value: true }));

vi.mock('~/compositions/useConfig', () => ({ default: () => config }));
vi.mock('~/lib/appLink', async (original) => ({
  ...(await original<typeof import('~/lib/appLink')>()),
  isIOS: () => ios.value,
}));

async function mountBanner() {
  const router = createRouter({
    history: createMemoryHistory('/crow'),
    routes: [{ path: '/:rest(.*)*', component: { template: '<div />' } }],
  });
  await router.push('/repos/7/pipeline/3/2#L14');
  const wrapper = mount(OpenInAppBanner, {
    global: {
      plugins: [router],
      mocks: { $t: (key: string) => key },
      stubs: { IconButton: { template: '<button data-dismiss />' } },
    },
  });
  return { router, wrapper };
}

describe('openInAppBanner', () => {
  beforeEach(() => {
    localStorage.clear();
    config.appLinkBase = 'https://crowci.com/o/';
    config.user = { id: 1 };
    ios.value = true;
  });

  it('links to the open step and log line below the root path, and follows navigation', async () => {
    const { router, wrapper } = await mountBanner();
    const target = () => decodeURIComponent(wrapper.get('a').attributes('href')!.split('#u=')[1]);
    expect(target()).toBe(`${window.location.origin}/crow/repos/7/pipeline/3/2#L14`);
    await router.push('/repos/7/pipeline/3/4');
    expect(target()).toBe(`${window.location.origin}/crow/repos/7/pipeline/3/4`);
  });

  it('does not tell the forwarding host which server it comes from', async () => {
    const { wrapper } = await mountBanner();
    expect(wrapper.get('a').attributes('referrerpolicy')).toBe('no-referrer');
  });

  it.each([
    ['app links are off', () => (config.appLinkBase = '')],
    ['nobody is signed in', () => (config.user = null)],
    ['the device is not an iPhone or iPad', () => (ios.value = false)],
  ])('stays hidden when %s', async (_, arrange) => {
    arrange();
    const { wrapper } = await mountBanner();
    expect(wrapper.find('a').exists()).toBe(false);
  });

  it('stays dismissed after mounting again', async () => {
    const { wrapper } = await mountBanner();
    await wrapper.get('[data-dismiss]').trigger('click');
    expect(wrapper.find('a').exists()).toBe(false);
    wrapper.unmount();
    expect((await mountBanner()).wrapper.find('a').exists()).toBe(false);
  });
});
