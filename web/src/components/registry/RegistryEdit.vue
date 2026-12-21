<template>
  <div v-if="innerValue">
    <form ref="formElement" novalidate @submit.prevent="save">
      <FieldGroup class="grid max-w-2xl gap-4 sm:grid-cols-2">
        <Field :data-invalid="!!errors.address" class="sm:col-span-2">
          <FieldLabel for="registry-address">{{ $t('registries.address.address') }}</FieldLabel>
          <Input
            id="registry-address"
            v-model="innerValue.address"
            class="font-mono"
            :placeholder="$t('registries.address.desc')"
            required
            :disabled="isEditing || isReadOnly"
            :aria-invalid="!!errors.address"
            aria-describedby="registry-address-error"
            @update:model-value="clearError('address')"
            @blur="validateField('address')"
          />
          <FieldError v-if="errors.address" id="registry-address-error">{{ errors.address }}</FieldError>
        </Field>

        <Field :data-invalid="!!errors.username">
          <FieldLabel for="registry-username">{{ $t('username') }}</FieldLabel>
          <Input
            id="registry-username"
            v-model="innerValue.username"
            required
            :disabled="isReadOnly"
            :aria-invalid="!!errors.username"
            aria-describedby="registry-username-error"
            @update:model-value="clearError('username')"
            @blur="validateField('username')"
          />
          <FieldError v-if="errors.username" id="registry-username-error">{{ errors.username }}</FieldError>
        </Field>

        <Field v-if="!isReadOnly" :data-invalid="!!errors.password">
          <FieldLabel for="registry-password">{{ $t('password') }}</FieldLabel>
          <Input
            id="registry-password"
            v-model="innerValue.password"
            type="password"
            autocomplete="new-password"
            :placeholder="isEditing ? $t('registries.password_placeholder_edit') : undefined"
            :required="!isEditing"
            :aria-invalid="!!errors.password"
            aria-describedby="registry-password-error"
            @update:model-value="clearError('password')"
            @blur="validateField('password')"
          />
          <FieldError v-if="errors.password" id="registry-password-error">{{ errors.password }}</FieldError>
        </Field>
      </FieldGroup>

      <FormErrorAlert class="mt-4" :error="formError" />

      <div v-if="!isReadOnly" class="mt-6 flex max-w-2xl justify-end gap-2">
        <Button type="button" variant="outline" @click="$emit('cancel')">
          {{ $t('cancel') }}
        </Button>
        <Button type="submit" :disabled="isSaving">
          <Icon v-if="isSaving" name="spinner" class="size-4 animate-spin mr-2" />
          {{ isEditing ? $t('registries.save') : $t('registries.add') }}
        </Button>
      </div>
    </form>
  </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, toRef, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import FormErrorAlert from '~/components/layout/FormErrorAlert.vue';
import { Button } from '~/components/ui/button';
import { Field, FieldError, FieldGroup, FieldLabel } from '~/components/ui/field';
import { Input } from '~/components/ui/input';
import { apiFormError } from '~/lib/api/form-error';
import type { ApiFormError } from '~/lib/api/form-error';
import type { Registry } from '~/lib/api/types';
import { REGISTRY_ERROR_MARKERS, validateRegistry } from '~/lib/registry-form';
import type { RegistryField } from '~/lib/registry-form';

const props = defineProps<{
  modelValue: Partial<Registry>;
  isSaving: boolean;
  /** The failed save, reported in the form rather than as a toast. */
  saveError?: unknown;
}>();

const emit = defineEmits<{
  (event: 'update:modelValue', value: Partial<Registry> | undefined): void;
  (event: 'save', value: Partial<Registry>): void;
  (event: 'cancel'): void;
}>();

const modelValue = toRef(props, 'modelValue');
const innerValue = computed({
  get: () => modelValue.value,
  set: (value) => {
    emit('update:modelValue', value);
  },
});
const isEditing = computed(() => !!innerValue.value?.id);
const isReadOnly = computed(() => !!innerValue.value?.readonly);

const { t } = useI18n();
const formElement = ref<HTMLFormElement>();
const formError = ref<ApiFormError<RegistryField>>();
const errors = ref<Partial<Record<RegistryField, string>>>({});

function validationErrors() {
  return validateRegistry(innerValue.value ?? {}, { requirePassword: !isEditing.value }, t);
}

// Blur only adds an error, so one from the server stays until the field is edited
// and the form does not shift under a click on the submit button.
function validateField(field: RegistryField) {
  const message = validationErrors()[field];
  if (message) {
    errors.value = { ...errors.value, [field]: message };
  }
}

function clearError(field: RegistryField) {
  errors.value = { ...errors.value, [field]: undefined };
}

async function focusFirstInvalid() {
  await nextTick();
  formElement.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
}

watch(
  () => props.saveError,
  (saveFailure) => {
    formError.value = undefined;
    if (!saveFailure) return;

    const failure = apiFormError<RegistryField>(saveFailure, REGISTRY_ERROR_MARKERS, 'address');
    if (failure.field) {
      errors.value = { ...errors.value, [failure.field]: failure.message };
      focusFirstInvalid();
    } else {
      formError.value = failure;
    }
  },
);

function save() {
  if (!innerValue.value) {
    return;
  }

  formError.value = undefined;
  errors.value = validationErrors();
  if (Object.keys(errors.value).length > 0) {
    focusFirstInvalid();
    return;
  }

  emit('save', innerValue.value);
}
</script>
