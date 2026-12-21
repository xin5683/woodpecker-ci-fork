<template>
  <Alert v-if="failure" variant="destructive" data-testid="form-error">
    <Icon name="alert" class="h-4 w-4" />
    <AlertTitle>{{ apiErrorTitle(failure.status, t) }}</AlertTitle>
    <AlertDescription class="wrap-break-word">
      {{ failure.message }}
      <slot />
    </AlertDescription>
  </Alert>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import { Alert, AlertDescription, AlertTitle } from '~/components/ui/alert';
import { apiErrorMessage, apiErrorTitle } from '~/lib/api/error-title';

const props = defineProps<{
  // A failed save, kept on the form until the next attempt.
  error?: unknown;
}>();

const { t } = useI18n();

const failure = computed(() => {
  if (!props.error) return undefined;
  const { status } = props.error as { status?: number };
  return { message: apiErrorMessage(props.error, t), status };
});
</script>
