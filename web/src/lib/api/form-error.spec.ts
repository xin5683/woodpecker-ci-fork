import { describe, expect, it } from 'vitest';

import { ApiRequestError } from '~/lib/api/client';

import { apiFormError } from './form-error';

const fields = { name: 'invalid secret name', value: 'invalid secret value' };

describe('apiFormError', () => {
  it('places a validation failure on the field it names', () => {
    const error = new ApiRequestError('Error inserting secret. invalid secret value: empty value', 422);

    expect(apiFormError(error, fields, 'name')).toMatchObject({ field: 'value', status: 422 });
  });

  it('places a conflict on the conflict field', () => {
    const error = new ApiRequestError('Secret "x" already exists for this repository', 409);

    expect(apiFormError(error, fields, 'name')).toEqual({
      field: 'name',
      message: 'Secret "x" already exists for this repository',
      status: 409,
    });
  });

  it('leaves anything else at form level', () => {
    expect(apiFormError(new ApiRequestError('database is down', 500), fields, 'name').field).toBeUndefined();
    expect(apiFormError(new Error('offline'), fields).message).toBe('offline');
  });
});
