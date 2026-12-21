<template>
  <div
    role="alert"
    data-testid="error-state"
    class="flex rounded-md border border-destructive/50 bg-tint-failure"
    :class="compact ? 'items-start gap-3 p-3' : 'h-fit! flex-none! flex-col items-center gap-3 px-6 py-10 text-center'"
  >
    <Icon name="ph:warning" class="shrink-0 text-destructive" :class="compact ? 'mt-0.5 size-5' : 'size-8'" />
    <div class="min-w-0 space-y-1" :class="compact ? 'flex-1' : 'max-w-prose'">
      <component
        :is="page ? 'h1' : 'p'"
        class="font-medium text-foreground"
        :class="compact ? 'text-sm' : page ? 'text-lg' : 'text-base'"
      >
        {{ title ?? $t('page_state.load_failed') }}
      </component>
      <p data-testid="error-state-reason" class="text-sm text-muted-foreground">{{ reason }}</p>
      <details v-if="detail" class="group text-xs text-muted-foreground">
        <summary class="inline-flex min-h-6 cursor-pointer items-center gap-1 hover:text-foreground">
          <Icon name="chevron-right" class="size-3 transition-transform group-open:rotate-90" />
          {{ $t('page_state.technical_details') }}
        </summary>
        <code class="mt-1 block text-left font-mono wrap-anywhere whitespace-pre-wrap">{{ detail }}</code>
      </details>
    </div>
    <Button v-if="status === 401" as="a" variant="outline" size="sm" class="shrink-0" :href="logoutUrl">
      {{ $t('page_state.log_in_again') }}
    </Button>
    <Button v-else variant="outline" size="sm" :disabled="retrying" class="shrink-0" @click="retry">
      <Icon :name="retrying ? 'spinner' : 'ph:arrow-clockwise'" class="size-4" :class="{ 'animate-spin': retrying }" />
      {{ $t('page_state.retry') }}
    </Button>
  </div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import useConfig from '~/compositions/useConfig';
import { ApiRequestError } from '~/lib/api/client';
import { dismissAllToasts, registerErrorState } from '~/lib/toast-stack';

const props = defineProps<{
  error: unknown;
  title?: string;
  compact?: boolean;
  retrying?: boolean;
  // The state replaces the whole page, so its title is the page heading.
  page?: boolean;
}>();

const emit = defineEmits<{
  retry: [];
}>();

const { t } = useI18n();

onBeforeUnmount(registerErrorState());

// The toast of the failed request would otherwise outlive a successful retry.
function retry() {
  dismissAllToasts();
  emit('retry');
}

const logoutUrl = `${useConfig().rootPath}/logout`;

const status = computed(() => (props.error instanceof ApiRequestError ? props.error.status : undefined));

// What the server itself said about the failure, if it said anything.
const explanation = computed(() => (props.error instanceof ApiRequestError ? props.error.detail : undefined));

const reason = computed(() => {
  if (status.value === undefined) return t('page_state.reason_network');
  if (status.value === 401) return t('stale_token_error');
  if (status.value === 403) return t('page_state.reason_forbidden');
  if (status.value === 429) return t('page_state.reason_rate_limited');
  // With a 503 the server names a service it needs and could not reach, such as
  // the forge. That says what to wait for, which the general sentence does not.
  if (status.value === 503 && explanation.value) return explanation.value;
  if (status.value >= 500) return t('page_state.reason_server');
  return t('page_state.reason_unknown');
});

const detail = computed(() => {
  const message = props.error instanceof Error ? props.error.message : String(props.error ?? '');
  return status.value === undefined ? message : `${status.value}: ${message}`;
});
</script>
