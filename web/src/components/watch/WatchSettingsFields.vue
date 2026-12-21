<template>
  <fieldset class="flex flex-col gap-2">
    <legend class="mb-2 text-sm font-medium">{{ $t('repo.watch.notify_via') }}</legend>

    <label for="watch-in-app" :class="cn(cardClass(modelValue.in_app, false), 'flex cursor-pointer items-start gap-3')">
      <Checkbox
        id="watch-in-app"
        class="mt-0.5"
        :checked="modelValue.in_app"
        data-testid="watch-in-app"
        @update:checked="(v) => update({ in_app: v === true })"
      />
      <span class="flex min-w-0 flex-1 flex-col gap-0.5">
        <span class="flex items-center gap-2 text-sm font-medium">
          <Icon name="ph:bell" class="size-4 text-muted-foreground" />
          {{ $t('repo.watch.in_app') }}
        </span>
        <span class="text-sm text-muted-foreground">{{ $t('repo.watch.in_app_desc') }}</span>
      </span>
    </label>

    <div :class="cardClass(emailOn, !emailAvailable)">
      <label
        for="watch-email"
        class="flex items-start gap-3"
        :class="emailAvailable ? 'cursor-pointer' : 'cursor-not-allowed'"
      >
        <Checkbox
          id="watch-email"
          class="mt-0.5"
          :checked="emailOn"
          :disabled="!emailAvailable"
          data-testid="watch-email"
          @update:checked="(v) => update({ email: v === true })"
        />
        <span class="flex min-w-0 flex-1 flex-col gap-0.5">
          <span
            class="flex items-center gap-2 text-sm font-medium"
            :class="{ 'text-muted-foreground': !emailAvailable }"
          >
            <Icon name="email-outline" class="size-4 text-muted-foreground" />
            {{ $t('repo.watch.email') }}
          </span>
          <span v-if="emailUnavailableReason" class="text-sm text-muted-foreground" data-testid="watch-email-hint">
            {{ emailUnavailableReason }}
          </span>
          <span v-else class="text-sm text-muted-foreground">{{ $t('repo.watch.email_desc') }}</span>
        </span>
      </label>

      <div v-if="emailOn" class="mt-3 ml-7 flex flex-col gap-2 border-t pt-3">
        <span class="text-xs font-medium tracking-wide text-muted-foreground uppercase">
          {{ $t('repo.watch.email_when') }}
        </span>
        <div v-for="ev in emailEvents" :key="ev.value" class="flex items-center gap-3">
          <Checkbox
            :id="`watch-event-${ev.value}`"
            :checked="modelValue.email_events.includes(ev.value)"
            :data-testid="`watch-event-${ev.value}`"
            @update:checked="(v) => toggleEvent(ev.value, v === true)"
          />
          <Label :for="`watch-event-${ev.value}`" class="font-normal">{{ ev.label }}</Label>
        </div>
        <p v-if="modelValue.email_events.length === 0" class="text-sm text-destructive" data-testid="watch-no-events">
          {{ $t('repo.watch.email_events_required') }}
        </p>
      </div>
    </div>

    <p v-if="!hasChannel" class="text-sm text-destructive" data-testid="watch-invalid">
      {{ $t('repo.watch.channel_required') }}
    </p>
  </fieldset>
</template>

<script lang="ts" setup>
import { computed, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import Icon from '~/components/atomic/Icon.vue';
import { Checkbox } from '~/components/ui/checkbox';
import { Label } from '~/components/ui/label';
import useConfig from '~/compositions/useConfig';
import type { NotificationEvent, WatchSettings } from '~/lib/api/types';
import { cn } from '~/lib/utils';
import { useAuthStore } from '~/store/auth';

const props = defineProps<{ modelValue: WatchSettings }>();
const emit = defineEmits<{
  'update:modelValue': [value: WatchSettings];
  valid: [valid: boolean];
}>();

const { t } = useI18n();
const smtpConfigured = useConfig().smtpConfigured;
const hasEmail = computed(() => !!useAuthStore().user?.email);
const emailAvailable = computed(() => smtpConfigured && hasEmail.value);
// Without SMTP or an address no email is sent, so a stored email channel is
// shown as off. The stored value is left alone until the user saves.
const emailOn = computed(() => emailAvailable.value && props.modelValue.email);
const emailUnavailableReason = computed(() => {
  if (!smtpConfigured) return t('repo.watch.smtp_not_configured');
  if (!hasEmail.value) return t('repo.watch.no_user_email');
  return '';
});

const emailEvents = computed<{ value: NotificationEvent; label: string }[]>(() => [
  { value: 'failure', label: t('repo.watch.event_failure') },
  { value: 'success', label: t('repo.watch.event_success') },
  { value: 'status_change', label: t('repo.watch.event_status_change') },
]);

const hasChannel = computed(() => props.modelValue.in_app || emailOn.value);
// The server falls back to failure emails when no event is picked, so an empty pick is rejected here.
const isValid = computed(() => hasChannel.value && (!emailOn.value || props.modelValue.email_events.length > 0));

watch(isValid, (v) => emit('valid', v), { immediate: true });

function cardClass(checked: boolean, disabled: boolean) {
  return cn(
    'rounded-md border p-3 transition-colors',
    !disabled && 'hover:bg-muted/40',
    checked && 'border-secondary/60 bg-secondary/5',
    disabled && 'bg-muted/20',
  );
}

function update(patch: Partial<WatchSettings>) {
  emit('update:modelValue', { ...props.modelValue, ...patch });
}

function toggleEvent(event: NotificationEvent, on: boolean) {
  const events = on
    ? [...new Set([...props.modelValue.email_events, event])]
    : props.modelValue.email_events.filter((e) => e !== event);
  update({ email_events: events });
}
</script>
