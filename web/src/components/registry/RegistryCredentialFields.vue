<template>
  <Field class="sm:col-span-2">
    <FieldLabel for="registry-type">{{ $t('registries.type.label') }}</FieldLabel>
    <Select :model-value="registryType" :disabled="isEditing || isReadOnly" @update:model-value="setType">
      <SelectTrigger id="registry-type" class="w-full sm:w-72" data-testid="registry-type">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem v-for="type in REGISTRY_TYPES" :key="type" :value="type">
          {{ registryTypeText(type, t).label }}
        </SelectItem>
      </SelectContent>
    </Select>
    <FieldDescription v-if="typeText.desc">{{ typeText.desc }}</FieldDescription>
  </Field>

  <slot name="address" :placeholder="typeText.addressPlaceholder" />

  <Field v-if="registryType === 'static'" :data-invalid="!!errors.username">
    <FieldLabel for="registry-username">{{ $t('username') }}</FieldLabel>
    <Input
      id="registry-username"
      :model-value="form.username"
      required
      :disabled="isReadOnly"
      :aria-invalid="!!errors.username"
      aria-describedby="registry-username-error"
      @update:model-value="update({ username: String($event) }, 'username')"
      @blur="$emit('validate', 'username')"
    />
    <FieldDescription v-if="isScaleway">{{ $t('registries.scaleway_hint') }}</FieldDescription>
    <FieldError v-if="errors.username" id="registry-username-error">{{ errors.username }}</FieldError>
  </Field>

  <Field v-if="registryType === 'aws_ecr'" :data-invalid="!!errors.access_key_id">
    <FieldLabel for="registry-access-key-id">{{ $t('registries.provider.access_key_id') }}</FieldLabel>
    <Input
      id="registry-access-key-id"
      :model-value="config.access_key_id"
      class="font-mono"
      required
      :disabled="isReadOnly"
      :aria-invalid="!!errors.access_key_id"
      aria-describedby="registry-access-key-id-error"
      @update:model-value="setConfig('access_key_id', $event)"
      @blur="$emit('validate', 'access_key_id')"
    />
    <FieldError v-if="errors.access_key_id" id="registry-access-key-id-error">{{ errors.access_key_id }}</FieldError>
  </Field>

  <template v-if="registryType === 'azure_acr'">
    <Field :data-invalid="!!errors.tenant_id">
      <FieldLabel for="registry-tenant-id">{{ $t('registries.provider.tenant_id') }}</FieldLabel>
      <Input
        id="registry-tenant-id"
        :model-value="config.tenant_id"
        class="font-mono"
        required
        :disabled="isReadOnly"
        :aria-invalid="!!errors.tenant_id"
        aria-describedby="registry-tenant-id-error"
        @update:model-value="setConfig('tenant_id', $event)"
        @blur="$emit('validate', 'tenant_id')"
      />
      <FieldError v-if="errors.tenant_id" id="registry-tenant-id-error">{{ errors.tenant_id }}</FieldError>
    </Field>
    <Field :data-invalid="!!errors.client_id">
      <FieldLabel for="registry-client-id">{{ $t('registries.provider.client_id') }}</FieldLabel>
      <Input
        id="registry-client-id"
        :model-value="config.client_id"
        class="font-mono"
        required
        :disabled="isReadOnly"
        :aria-invalid="!!errors.client_id"
        aria-describedby="registry-client-id-error"
        @update:model-value="setConfig('client_id', $event)"
        @blur="$emit('validate', 'client_id')"
      />
      <FieldError v-if="errors.client_id" id="registry-client-id-error">{{ errors.client_id }}</FieldError>
    </Field>
  </template>

  <Field
    v-if="!isReadOnly"
    :data-invalid="!!errors.password"
    :class="registryType === 'gcp_artifact_registry' ? 'sm:col-span-2' : undefined"
  >
    <FieldLabel for="registry-password">{{ typeText.secretLabel }}</FieldLabel>
    <Textarea
      v-if="registryType === 'gcp_artifact_registry'"
      id="registry-password"
      :model-value="form.password"
      class="min-h-32 font-mono text-xs"
      spellcheck="false"
      :placeholder="isEditing ? $t('registries.secret_placeholder_edit') : SERVICE_ACCOUNT_KEY_PLACEHOLDER"
      :required="!isEditing"
      :aria-invalid="!!errors.password"
      aria-describedby="registry-password-error"
      @update:model-value="update({ password: String($event) }, 'password')"
      @blur="$emit('validate', 'password')"
    />
    <Input
      v-else
      id="registry-password"
      :model-value="form.password"
      type="password"
      autocomplete="new-password"
      :placeholder="isEditing ? editPasswordPlaceholder : undefined"
      :required="!isEditing"
      :aria-invalid="!!errors.password"
      aria-describedby="registry-password-error"
      @update:model-value="update({ password: String($event) }, 'password')"
      @blur="$emit('validate', 'password')"
    />
    <FieldError v-if="errors.password" id="registry-password-error">{{ errors.password }}</FieldError>
  </Field>

  <template v-if="registryType === 'aws_ecr'">
    <Field>
      <FieldLabel for="registry-region">{{ $t('registries.provider.region') }}</FieldLabel>
      <Input
        id="registry-region"
        :model-value="config.region"
        class="font-mono"
        :placeholder="$t('registries.provider.region_placeholder')"
        :disabled="isReadOnly"
        @update:model-value="setConfig('region', $event)"
      />
    </Field>
    <Field>
      <FieldLabel for="registry-role-arn">{{ $t('registries.provider.role_arn') }}</FieldLabel>
      <Input
        id="registry-role-arn"
        :model-value="config.role_arn"
        class="font-mono"
        :placeholder="$t('registries.provider.optional')"
        :disabled="isReadOnly"
        @update:model-value="setConfig('role_arn', $event)"
      />
    </Field>
  </template>
</template>

<script lang="ts" setup>
import { computed, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { Field, FieldDescription, FieldError, FieldLabel } from '~/components/ui/field';
import { Input } from '~/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select';
import { Textarea } from '~/components/ui/textarea';
import type { RegistryProviderConfig, RegistryType } from '~/lib/api/types';
import { REGISTRY_TYPES, SCALEWAY_USERNAME, isScalewayRegistry, registryTypeText } from '~/lib/registry-form';
import type { RegistryField, RegistryFormValues } from '~/lib/registry-form';

const props = defineProps<{
  errors: Partial<Record<RegistryField, string>>;
  isEditing: boolean;
  isReadOnly?: boolean;
}>();

const emit = defineEmits<{
  (event: 'clearError', field: RegistryField): void;
  (event: 'validate', field: RegistryField): void;
}>();

const form = defineModel<RegistryFormValues>('form', { required: true });

const SERVICE_ACCOUNT_KEY_PLACEHOLDER = '{ "type": "service_account", … }';

const { t } = useI18n();

const registryType = computed<RegistryType>(() => form.value.type ?? 'static');
const config = computed<RegistryProviderConfig>(() => form.value.provider_config ?? {});
const typeText = computed(() => registryTypeText(registryType.value, t));
const editPasswordPlaceholder = computed(() =>
  registryType.value === 'static' ? t('registries.password_placeholder_edit') : t('registries.secret_placeholder_edit'),
);

const isScaleway = computed(() => registryType.value === 'static' && isScalewayRegistry(form.value.address));

// Scaleway's registry needs no particular username, so a Scaleway address fills
// in the one its docs use when none is set yet.
watch(isScaleway, (scaleway) => {
  if (scaleway && !form.value.username && !props.isReadOnly) {
    update({ username: SCALEWAY_USERNAME }, 'username');
  }
});

function update(change: Partial<RegistryFormValues>, field: RegistryField) {
  form.value = { ...form.value, ...change };
  emit('clearError', field);
}

function setType(value: unknown) {
  if (typeof value !== 'string' || props.isEditing) return;
  // A provider keeps no username and a static registry no provider settings.
  form.value = { ...form.value, type: value as RegistryType, username: '', provider_config: {} };
  for (const field of ['username', 'password', 'access_key_id', 'tenant_id', 'client_id'] as const) {
    emit('clearError', field);
  }
}

function setConfig(key: keyof RegistryProviderConfig, value: string | number) {
  form.value = { ...form.value, provider_config: { ...form.value.provider_config, [key]: String(value) } };
  if (key === 'access_key_id' || key === 'tenant_id' || key === 'client_id') {
    emit('clearError', key);
  }
}
</script>
