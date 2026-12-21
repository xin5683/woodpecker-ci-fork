import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useAuthStore } from './auth';

vi.mock('~/compositions/useConfig', () => ({
  default: () => ({ rootPath: '/ci', user: { id: 1, login: 'jane' } }),
}));

vi.mock('~/compositions/useUserConfig', () => ({
  default: () => ({ setUserConfig: vi.fn() }),
}));

describe('forceReauthentication', () => {
  let location: { href: string; pathname: string; search: string };

  beforeEach(() => {
    setActivePinia(createPinia());
    location = { href: '', pathname: '/ci/repos/1', search: '' };
    vi.stubGlobal('location', location);
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('')));
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('signs out, then sends the user to the login page with the reason', async () => {
    const store = useAuthStore();

    await store.forceReauthentication();

    expect(fetch).toHaveBeenCalledWith('/ci/logout', { credentials: 'same-origin' });
    expect(location.href).toBe('/ci/login?error=forge_token_expired');
    expect(store.isAuthenticated).toBe(false);
  });

  it('runs only once when many requests fail together', async () => {
    const store = useAuthStore();

    await Promise.all([store.forceReauthentication(), store.forceReauthentication()]);

    expect(fetch).toHaveBeenCalledOnce();
  });

  it('still redirects when signing out fails', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')));
    const store = useAuthStore();

    await store.forceReauthentication();

    expect(location.href).toBe('/ci/login?error=forge_token_expired');
  });
});
