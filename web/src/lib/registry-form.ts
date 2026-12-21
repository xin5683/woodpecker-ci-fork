export type RegistryField = 'address' | 'username' | 'password';

// The hostname rule the server applies: images match registries by hostname only.
const NOT_A_HOST_REGEX = /[/?#@\s]/;

export const REGISTRY_ERROR_MARKERS: Record<RegistryField, string> = {
  address: 'invalid registry address',
  username: 'invalid registry username',
  password: 'invalid registry password',
};

interface RegistryFormValues {
  address?: string;
  username?: string;
  password?: string;
}

export function validateRegistry(
  form: RegistryFormValues,
  { requirePassword }: { requirePassword: boolean },
  t: (key: string) => string,
): Partial<Record<RegistryField, string>> {
  const errors: Partial<Record<RegistryField, string>> = {};
  if ((form.address ?? '') === '') {
    errors.address = t('registries.validation.address_required');
  } else if (NOT_A_HOST_REGEX.test(form.address ?? '')) {
    errors.address = t('registries.validation.address_host');
  }
  if ((form.username ?? '') === '') {
    errors.username = t('registries.validation.username_required');
  }
  if (requirePassword && (form.password ?? '') === '') {
    errors.password = t('registries.validation.password_required');
  }
  return errors;
}
