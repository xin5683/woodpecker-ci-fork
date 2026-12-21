<template>
  <div class="flex min-h-screen w-full items-center justify-center bg-background p-4 text-foreground">
    <Card class="w-full max-w-md">
      <CardHeader class="items-center gap-3 text-center">
        <component :is="isDark ? CrowLogo : CrowLogoDark" class="size-10 shrink-0" aria-hidden="true" />
        <h1 class="heading-page">
          {{ $t('app_login.title', { login: auth.user?.login ?? '' }) }}
        </h1>
      </CardHeader>
      <CardContent class="flex flex-col gap-4">
        <p v-if="!request" id="app-login-invalid" class="text-destructive" role="alert">
          {{ $t('app_login.invalid_request') }}
        </p>
        <p
          v-else-if="outcome === 'approved'"
          id="app-login-done"
          class="text-center text-muted-foreground"
          role="status"
        >
          {{ $t('app_login.done') }}
        </p>
        <p
          v-else-if="outcome === 'cancelled'"
          id="app-login-cancelled"
          class="text-center text-muted-foreground"
          role="status"
        >
          {{ $t('app_login.cancelled') }}
        </p>
        <template v-else>
          <dl v-if="request.device" class="flex flex-col gap-1">
            <dt class="text-sm text-muted-foreground">{{ $t('app_login.device') }}</dt>
            <dd id="app-login-device" class="font-medium break-words">{{ request.device }}</dd>
          </dl>
          <div class="flex flex-col gap-2">
            <p class="text-sm text-muted-foreground">{{ $t('app_login.scopes') }}</p>
            <ul id="app-login-scopes" class="flex flex-col gap-1.5">
              <li v-for="scope in scopes" :key="scope.name" class="flex items-baseline gap-2">
                <code class="shrink-0 rounded bg-muted px-1.5 py-0.5 text-xs">{{ scope.name }}</code>
                <span class="text-sm">{{ scope.label }}</span>
              </li>
            </ul>
          </div>
          <p class="text-sm text-muted-foreground">{{ $t('app_login.revoke_hint') }}</p>
          <p v-if="error" id="app-login-error" class="text-sm text-destructive" role="alert">
            {{ $t('app_login.failed', { error }) }}
          </p>
          <div class="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <Button id="app-login-cancel" variant="outline" :disabled="approving" @click="cancel">
              {{ $t('cancel') }}
            </Button>
            <Button id="app-login-approve" :disabled="approving" @click="approve">
              <Icon v-if="approving" name="spinner" class="h-4 w-4 animate-spin" aria-hidden="true" />
              {{ approving ? $t('app_login.approving') : $t('app_login.approve') }}
            </Button>
          </div>
        </template>
      </CardContent>
    </Card>
  </div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';

import CrowLogoDark from '~/assets/logo-dark.svg?component';
import CrowLogo from '~/assets/logo.svg?component';
import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import { Card, CardContent, CardHeader } from '~/components/ui/card';
import useApiClient from '~/compositions/useApiClient';
import useAuthentication from '~/compositions/useAuthentication';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useTheme } from '~/compositions/useTheme';
import { appLoginRedirect, parseAppLoginRequest } from '~/lib/appLogin';

const route = useRoute();
const apiClient = useApiClient();
const auth = useAuthentication();
const { theme } = useTheme();
const { t } = useI18n();

const isDark = computed(() => theme.value === 'dark');
const request = parseAppLoginRequest(route.query);

const scopes = computed(() => [
  { name: 'repo:read', label: t('app_login.scope_repo_read') },
  { name: 'repo:write', label: t('app_login.scope_repo_write') },
  { name: 'repo:admin', label: t('app_login.scope_repo_admin') },
  { name: 'user:read', label: t('app_login.scope_user_read') },
]);

const approving = ref(false);
const error = ref('');
const outcome = ref<'approved' | 'cancelled' | undefined>();

useCrowTitle(computed(() => [t('app_login.approve')]));

async function approve() {
  if (!request) return;
  approving.value = true;
  error.value = '';
  try {
    const { code } = await apiClient.createAppLoginCode({
      code_challenge: request.codeChallenge,
      device: request.device,
    });
    outcome.value = 'approved';
    window.location.href = appLoginRedirect({ code, state: request.state });
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err);
  } finally {
    approving.value = false;
  }
}

function cancel() {
  if (!request) return;
  outcome.value = 'cancelled';
  window.location.href = appLoginRedirect({ error: 'access_denied', state: request.state });
}
</script>
