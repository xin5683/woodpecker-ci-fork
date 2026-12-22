import { describe, expect, it } from 'vitest';

import { isScalewayRegistry, validateRegistry } from './registry-form';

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

describe('validateRegistry for provider types', () => {
  it('needs no username for a provider type', () => {
    expect(
      validateRegistry(
        {
          address: 'europe-docker.pkg.dev',
          type: 'gcp_artifact_registry',
          password: '{"type":"service_account"}',
        },
        { requirePassword: true },
        t,
      ),
    ).toEqual({});
  });

  it('requires the access key ID and secret of Amazon ECR', () => {
    expect(
      validateRegistry(
        { address: '123456789012.dkr.ecr.eu-central-1.amazonaws.com', type: 'aws_ecr' },
        { requirePassword: true },
        t,
      ),
    ).toEqual({
      access_key_id: 'registries.validation.access_key_id_required',
      password: 'registries.validation.secret_required.aws_ecr',
    });
  });

  it('requires the tenant and client of Azure Container Registry', () => {
    expect(
      validateRegistry(
        { address: 'crow.azurecr.io', type: 'azure_acr', password: 'secret' },
        { requirePassword: true },
        t,
      ),
    ).toEqual({
      tenant_id: 'registries.validation.tenant_id_required',
      client_id: 'registries.validation.client_id_required',
    });
  });
});

describe('isScalewayRegistry', () => {
  it.each(['rg.fr-par.scw.cloud', 'rg.nl-ams.scw.cloud', 'rg.pl-waw.scw.cloud', 'rg.it-mil.scw.eu'])(
    'matches %s',
    (address) => {
      expect(isScalewayRegistry(address)).toBe(true);
    },
  );

  it.each(['ghcr.io', 'rg.fr-par.scw.cloud.example.com', 'scw.cloud', undefined])('rejects %s', (address) => {
    expect(isScalewayRegistry(address)).toBe(false);
  });
});
