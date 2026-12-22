import type { RegistryProviderConfig, RegistryType } from '~/lib/api/types';

export type RegistryField = 'address' | 'username' | 'password' | 'access_key_id' | 'tenant_id' | 'client_id';

export const REGISTRY_TYPES: RegistryType[] = ['static', 'aws_ecr', 'gcp_artifact_registry', 'azure_acr'];

// Scaleway Container Registry hosts, one per region: rg.fr-par.scw.cloud, and
// rg.it-mil.scw.eu for Milan.
const SCALEWAY_HOST_REGEX = /^rg\.[a-z]+-[a-z]+\.scw\.(?:cloud|eu)$/;

// Scaleway's registry takes any username with an API key secret; its docs use nologin.
export const SCALEWAY_USERNAME = 'nologin';

export function isScalewayRegistry(address: string | undefined): boolean {
  return SCALEWAY_HOST_REGEX.test(address ?? '');
}

// The hostname rule the server applies: images match registries by hostname only.
const NOT_A_HOST_REGEX = /[/?#@\s]/;

export const REGISTRY_ERROR_MARKERS: Record<RegistryField, string> = {
  address: 'invalid registry address',
  username: 'invalid registry username',
  password: 'invalid registry password',
  access_key_id: 'AWS access key ID',
  tenant_id: 'tenant ID',
  client_id: 'client ID',
};

export interface RegistryFormValues {
  address?: string;
  username?: string;
  password?: string;
  type?: RegistryType;
  provider_config?: RegistryProviderConfig;
}

export interface RegistryTypeText {
  label: string;
  desc: string;
  addressPlaceholder: string;
  secretLabel: string;
  secretRequired: string;
}

// The texts of a registry type. Keys are spelled out because translation keys
// must be literal.
export function registryTypeText(type: RegistryType, t: (key: string) => string): RegistryTypeText {
  switch (type) {
    case 'aws_ecr':
      return {
        label: t('registries.types.aws_ecr'),
        desc: t('registries.type.desc.aws_ecr'),
        addressPlaceholder: t('registries.address.placeholder.aws_ecr'),
        secretLabel: t('registries.secret.aws_ecr'),
        secretRequired: t('registries.validation.secret_required.aws_ecr'),
      };
    case 'gcp_artifact_registry':
      return {
        label: t('registries.types.gcp_artifact_registry'),
        desc: t('registries.type.desc.gcp_artifact_registry'),
        addressPlaceholder: t('registries.address.placeholder.gcp_artifact_registry'),
        secretLabel: t('registries.secret.gcp_artifact_registry'),
        secretRequired: t('registries.validation.secret_required.gcp_artifact_registry'),
      };
    case 'azure_acr':
      return {
        label: t('registries.types.azure_acr'),
        desc: t('registries.type.desc.azure_acr'),
        addressPlaceholder: t('registries.address.placeholder.azure_acr'),
        secretLabel: t('registries.secret.azure_acr'),
        secretRequired: t('registries.validation.secret_required.azure_acr'),
      };
    case 'static':
      return {
        label: t('registries.types.static'),
        desc: '',
        addressPlaceholder: t('registries.address.desc'),
        secretLabel: t('password'),
        secretRequired: t('registries.validation.password_required'),
      };
  }
}

export function validateRegistry(
  form: RegistryFormValues,
  { requirePassword }: { requirePassword: boolean },
  t: (key: string) => string,
): Partial<Record<RegistryField, string>> {
  const errors: Partial<Record<RegistryField, string>> = {};
  const type = form.type ?? 'static';
  const config = form.provider_config ?? {};

  if ((form.address ?? '') === '') {
    errors.address = t('registries.validation.address_required');
  } else if (NOT_A_HOST_REGEX.test(form.address ?? '')) {
    errors.address = t('registries.validation.address_host');
  }
  if (type === 'static' && (form.username ?? '') === '') {
    errors.username = t('registries.validation.username_required');
  }
  if (type === 'aws_ecr' && (config.access_key_id ?? '') === '') {
    errors.access_key_id = t('registries.validation.access_key_id_required');
  }
  if (type === 'azure_acr') {
    if ((config.tenant_id ?? '') === '') {
      errors.tenant_id = t('registries.validation.tenant_id_required');
    }
    if ((config.client_id ?? '') === '') {
      errors.client_id = t('registries.validation.client_id_required');
    }
  }
  if (requirePassword && (form.password ?? '') === '') {
    errors.password = registryTypeText(type, t).secretRequired;
  }
  return errors;
}
