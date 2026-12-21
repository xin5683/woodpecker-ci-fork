import { afterEach, describe, expect, it, vi } from 'vitest';

import type { useAuthStore } from '~/store/auth';

import ApiClient, { ApiRequestError } from './client';

// Huma answers a failed request with RFC 9457 problem details.
function problem(status: number, detail: string) {
  return new Response(JSON.stringify({ title: 'Unauthorized', status, detail }), {
    status,
    headers: { 'Content-Type': 'application/problem+json' },
  });
}

function setup(res: Response) {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(res));
  const authStore = {
    isAuthenticated: true,
    isSessionExpired: false,
    isRedirecting: false,
    invalidateSession: vi.fn(),
    forceReauthentication: vi.fn(),
    registerAbortController: vi.fn(),
    removeAbortController: vi.fn(),
  };
  const client = new ApiClient('', null, 'csrf');
  client.setAuthStore(authStore as unknown as ReturnType<typeof useAuthStore>);
  const onerror = vi.fn();
  client.setErrorHandler(onerror);
  return { client, authStore, onerror };
}

describe('apiClient 401 handling', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('keeps the session when the directory rejects the credentials', async () => {
    const { client, authStore, onerror } = setup(problem(401, 'invalid_credentials'));

    const err: unknown = await client
      ._post('/api/user/identities/ldap', { username: 'jane', password: 'x' })
      .catch((error: unknown) => error);

    expect(err).toBeInstanceOf(ApiRequestError);
    expect((err as ApiRequestError).status).toBe(401);
    expect((err as ApiRequestError).message).toBe('invalid_credentials');
    expect(authStore.invalidateSession).not.toHaveBeenCalled();
    expect(onerror).toHaveBeenCalledOnce();
  });

  it('invalidates the session on any other 401', async () => {
    const { client, authStore } = setup(problem(401, 'session expired'));

    await expect(client._get('/api/user')).rejects.toBeInstanceOf(ApiRequestError);

    expect(authStore.invalidateSession).toHaveBeenCalledOnce();
  });

  it('signs the user out when their forge token cannot be refreshed', async () => {
    const res = new Response(
      JSON.stringify({
        error: 'Your authorization has expired and could not be refreshed. Please log in again.',
        code: 'TOKEN_REFRESH_FAILED',
      }),
      { status: 401, headers: { 'Content-Type': 'application/json; charset=utf-8' } },
    );
    const { client, authStore, onerror } = setup(res);

    await expect(client._get('/api/user')).rejects.toBeInstanceOf(ApiRequestError);

    expect(authStore.forceReauthentication).toHaveBeenCalledOnce();
    expect(authStore.invalidateSession).not.toHaveBeenCalled();
    expect(onerror).not.toHaveBeenCalled();
  });

  it('skips the error handler for a silent request', async () => {
    const { client, onerror } = setup(problem(401, 'invalid_credentials'));

    await expect(client._post('/api/user/identities/ldap', {}, { silent: true })).rejects.toBeInstanceOf(
      ApiRequestError,
    );

    expect(onerror).not.toHaveBeenCalled();
  });
});

describe('apiClient error messages', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('passes plain text errors through without the status text', async () => {
    const res = new Response('Permission users:read required\n', {
      status: 403,
      statusText: 'Forbidden',
      headers: { 'Content-Type': 'text/plain' },
    });
    const { client, onerror } = setup(res);

    await client._get('/api/v1/users').catch(() => undefined);

    expect(onerror).toHaveBeenCalledWith(expect.objectContaining({ message: 'Permission users:read required' }));
  });

  it.each(['message', 'error'])('reads the text of a JSON body with a %s field', async (field) => {
    const { client, onerror } = setup(
      new Response(JSON.stringify({ [field]: 'internal server error' }), {
        status: 500,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    await client._get('/api/v1/repos').catch(() => undefined);

    expect(onerror).toHaveBeenCalledWith(expect.objectContaining({ message: 'internal server error' }));
  });

  it('keeps the detail of a problem as the explanation of the server', async () => {
    const detail = 'The forge could not be reached. Try again later.';
    const { client } = setup(problem(503, detail));

    await expect(client._get('/api/v1/orgs/2/secrets')).rejects.toMatchObject({ status: 503, message: detail, detail });
  });

  it('has no explanation for a failure that only names its status', async () => {
    const res = new Response(JSON.stringify({ title: 'Service Unavailable', status: 503 }), {
      status: 503,
      headers: { 'Content-Type': 'application/problem+json' },
    });
    const { client } = setup(res);

    const err: unknown = await client._get('/api/v1/orgs/2/secrets').catch((error: unknown) => error);

    expect(err).toBeInstanceOf(ApiRequestError);
    expect((err as ApiRequestError).message).toBe('Service Unavailable');
    expect((err as ApiRequestError).detail).toBeUndefined();
  });

  it('replaces an HTML error page with the status text', async () => {
    const res = new Response('<html><body><h1>502 Bad Gateway</h1></body></html>', {
      status: 502,
      statusText: 'Bad Gateway',
      headers: { 'Content-Type': 'text/html' },
    });
    const { client, onerror } = setup(res);

    await client._get('/api/v1/users').catch(() => undefined);

    expect(onerror).toHaveBeenCalledWith(expect.objectContaining({ message: 'Bad Gateway' }));
  });

  it('reports a write that never reached the server, but not a read', async () => {
    const { client, onerror } = setup(new Response());
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));

    await expect(client._get('/api/user')).rejects.toBeInstanceOf(TypeError);
    expect(onerror).not.toHaveBeenCalled();

    await expect(client._post('/api/v1/queue/pause')).rejects.toBeInstanceOf(TypeError);
    expect(onerror).toHaveBeenCalledWith({
      status: 0,
      message: 'Failed to fetch',
      config: { method: 'POST', url: '/api/v1/queue/pause' },
    });
  });
});
