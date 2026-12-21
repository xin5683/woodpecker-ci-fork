import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';

import en from '~/assets/locales/en.json';

import AppLogin from './AppLogin.vue';

const createAppLoginCode = vi.fn();
let routeQuery: Record<string, string> = {};

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ createAppLoginCode }),
}));

vi.mock('~/compositions/useAuthentication', () => ({
  default: () => ({ user: { login: 'jane' } }),
}));

vi.mock('~/compositions/useCrowTitle', () => ({ useCrowTitle: () => {} }));

vi.mock('~/compositions/useTheme', async () => {
  const { ref } = await import('vue');
  return { useTheme: () => ({ theme: ref('light') }) };
});

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: routeQuery }),
}));

const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

const challenge = 'E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM';

function mountView() {
  return mount(AppLogin, { global: { plugins: [i18n], stubs: { Icon: true } } });
}

describe('appLogin', () => {
  const location = { href: '' };

  beforeEach(() => {
    createAppLoginCode.mockReset();
    location.href = '';
    vi.stubGlobal('location', location);
    routeQuery = { state: 'st/1', code_challenge: challenge, code_challenge_method: 'S256', device: 'Jane’s iPhone' };
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('asks for consent with the login, the device and the scopes', () => {
    const wrapper = mountView();
    expect(wrapper.find('h1').text()).toBe('Sign in to Crow mobile as jane?');
    expect(wrapper.find('#app-login-device').text()).toBe('Jane’s iPhone');
    const scopes = wrapper.find('#app-login-scopes').text();
    for (const scope of ['repo:read', 'repo:write', 'repo:admin', 'user:read']) {
      expect(scopes).toContain(scope);
    }
    expect(scopes).not.toContain('admin:');
  });

  it('creates a code on approval and hands it to the app', async () => {
    createAppLoginCode.mockResolvedValue({ code: 'the-code' });
    const wrapper = mountView();
    await wrapper.find('#app-login-approve').trigger('click');
    await flushPromises();
    expect(createAppLoginCode).toHaveBeenCalledWith({ code_challenge: challenge, device: 'Jane’s iPhone' });
    expect(location.href).toBe('crowci://auth?code=the-code&state=st%2F1');
    expect(wrapper.find('#app-login-done').exists()).toBe(true);
  });

  it('shows the error and stays on the page when the code cannot be created', async () => {
    createAppLoginCode.mockRejectedValue(new Error('boom'));
    const wrapper = mountView();
    await wrapper.find('#app-login-approve').trigger('click');
    await flushPromises();
    expect(location.href).toBe('');
    expect(wrapper.find('#app-login-error').text()).toContain('boom');
  });

  it('reports a cancelled sign-in to the app', async () => {
    const wrapper = mountView();
    await wrapper.find('#app-login-cancel').trigger('click');
    expect(createAppLoginCode).not.toHaveBeenCalled();
    expect(location.href).toBe('crowci://auth?error=access_denied&state=st%2F1');
  });

  it('refuses an incomplete request', () => {
    routeQuery = { state: 'st', code_challenge: challenge };
    const wrapper = mountView();
    expect(wrapper.find('#app-login-invalid').exists()).toBe(true);
    expect(wrapper.find('#app-login-approve').exists()).toBe(false);
  });
});
