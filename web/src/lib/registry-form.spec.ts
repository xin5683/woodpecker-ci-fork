import { describe, expect, it } from 'vitest';

import { validateRegistry } from './registry-form';

const t = (key: string) => key;

describe('validateRegistry', () => {
  it('requires every field when creating', () => {
    expect(validateRegistry({}, { requirePassword: true }, t)).toEqual({
      address: 'registries.validation.address_required',
      username: 'registries.validation.username_required',
      password: 'registries.validation.password_required',
    });
  });

  it('keeps the stored password when editing', () => {
    expect(validateRegistry({ address: 'ghcr.io', username: 'me' }, { requirePassword: false }, t)).toEqual({});
  });

  it.each(['https://ghcr.io', 'ghcr.io/org', 'user@ghcr.io', 'gh cr.io'])('rejects %s as a hostname', (address) => {
    expect(validateRegistry({ address, username: 'me', password: 'x' }, { requirePassword: true }, t).address).toBe(
      'registries.validation.address_host',
    );
  });

  it('accepts a host with a port', () => {
    const errors = validateRegistry(
      { address: 'registry.example.com:5000', username: 'me', password: 'x' },
      { requirePassword: true },
      t,
    );

    expect(errors).toEqual({});
  });
});
