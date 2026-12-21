import { describe, expect, it } from 'vitest';

import { ApiRequestError } from './client';
import { apiErrorMessage, apiErrorTitle, failedWriteTitle, isNotFoundError } from './error-title';

describe('apiErrorTitle', () => {
  it.each([
    [400, 'errors.invalid_request'],
    [422, 'errors.invalid_request'],
    [403, 'errors.forbidden'],
    [409, 'errors.conflict'],
    [429, 'errors.rate_limited'],
    [500, 'errors.server_error'],
    [503, 'errors.server_error'],
    [418, 'notify_title_error'],
    [undefined, 'notify_title_error'],
  ])('maps %s to %s', (status, key) => {
    expect(apiErrorTitle(status, (k) => k)).toBe(key);
  });
});

describe('failedWriteTitle', () => {
  const t = (key: string, params?: Record<string, unknown>) => (params ? `${key} ${JSON.stringify(params)}` : key);

  it.each([
    [
      'DELETE',
      '/api/v1/repos/1/secrets/kubeconfig_prod',
      'errors.write.delete {"target":"errors.write.resource.secret kubeconfig_prod"}',
    ],
    ['DELETE', '/api/v1/orgs/2/secrets/a%2Fb', 'errors.write.delete {"target":"errors.write.resource.secret a/b"}'],
    ['PATCH', '/api/v1/secrets/token', 'errors.write.update {"target":"errors.write.resource.secret token"}'],
    ['POST', '/api/v1/repos/1/secrets', 'errors.write.create {"target":"errors.write.resource.secret"}'],
    [
      'DELETE',
      '/api/v1/repos/1/registries/ghcr.io',
      'errors.write.delete {"target":"errors.write.resource.registry ghcr.io"}',
    ],
    ['DELETE', '/api/v1/users/octocat', 'errors.write.delete {"target":"errors.write.resource.user octocat"}'],
    ['DELETE', '/api/v1/repos/1/cron/4', 'errors.write.delete {"target":"errors.write.resource.cron"}'],
    ['DELETE', '/api/v1/agents/4', 'errors.write.delete {"target":"errors.write.resource.agent"}'],
    [
      'DELETE',
      '/api/v1/user/access-tokens/batch',
      'errors.write.delete {"target":"errors.write.resource.access_token"}',
    ],
    ['PATCH', '/api/v1/repos/1', 'errors.write.save_repo_settings {}'],
    ['DELETE', '/api/v1/repos/1?remove=true', 'errors.write.delete_repo {}'],
    ['POST', '/api/v1/repos/1/pipelines/45', 'errors.write.restart_pipeline {"number":"45"}'],
    ['POST', '/api/v1/repos/1/pipelines/45?fork=true', 'errors.write.restart_pipeline {"number":"45"}'],
    ['POST', '/api/v1/repos/1/pipelines/45/cancel', 'errors.write.cancel_pipeline {"number":"45"}'],
    ['POST', '/api/v1/repos/1/pipelines/45/approve', 'errors.write.approve_pipeline {"number":"45"}'],
    ['POST', '/api/v1/repos/1/pipelines/45/workflows/3/steps/9/rerun', 'errors.write.rerun_step {"number":"45"}'],
    ['POST', '/api/v1/admin/maintenance/run', 'errors.write.run_maintenance {}'],
    ['PUT', '/api/v1/admin/maintenance/config/vacuum', 'errors.write.save_maintenance {}'],
    ['POST', '/api/v1/queue/pause', 'errors.write.pause_queue {}'],
    ['POST', '/api/v1/agents/4/restart', 'errors.write.restart_agent {}'],
  ])('names %s %s', (method, url, title) => {
    expect(failedWriteTitle(method, url, t)).toBe(title);
  });

  it('leaves reads and unknown writes to the status title', () => {
    expect(failedWriteTitle('GET', '/api/v1/repos/1/secrets/a', t)).toBeUndefined();
    expect(failedWriteTitle(undefined, '/api/v1/repos/1', t)).toBeUndefined();
    expect(failedWriteTitle('POST', '/api/v1/something/new', t)).toBeUndefined();
  });
});

describe('isNotFoundError', () => {
  it('recognises a 404 from the API and nothing else', () => {
    expect(isNotFoundError(new ApiRequestError('gone', 404))).toBe(true);
    expect(isNotFoundError(new ApiRequestError('boom', 500))).toBe(false);
    expect(isNotFoundError(new Error('offline'))).toBe(false);
    expect(isNotFoundError(undefined)).toBe(false);
  });
});

describe('apiErrorMessage', () => {
  const t = (key: string) => key;

  it('strips what the server meant for logs', () => {
    expect(apiErrorMessage(new Error('[linter] bad step Endpoint: /api/v1/x'), t)).toBe('bad step');
  });

  it('words a request that never reached the server', () => {
    expect(apiErrorMessage(new TypeError('Failed to fetch'), t)).toBe('errors.network');
  });

  it('keeps the message of a form error', () => {
    expect(apiErrorMessage({ message: 'name taken', status: 409 }, t)).toBe('name taken');
  });
});
