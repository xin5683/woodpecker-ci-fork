<template>
  <div class="grid min-h-screen w-full bg-background text-foreground lg:grid-cols-2">
    <div class="flex min-w-0 flex-col px-6 py-6 md:px-12 md:py-8">
      <div class="flex items-center gap-2">
        <component :is="isDark ? CrowLogo : CrowLogoDark" class="size-7 shrink-0" aria-hidden="true" />
        <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
        <span class="heading-section font-label">crow</span>
      </div>
      <div class="flex flex-1 flex-col justify-center py-12">
        <div class="mx-auto flex w-full max-w-sm flex-col gap-4">
          <!-- Different heading and message for linking mode -->
          <template v-if="isLinkingMode">
            <h1 class="heading-page">{{ $t('link_forge_title') }}</h1>
            <p class="mb-2 text-muted-foreground">
              {{ isLinkRequired ? $t('link_forge_required_message') : $t('link_forge_message') }}
            </p>
          </template>
          <template v-else-if="isAddAccountMode">
            <h1 class="heading-page">{{ $t('account_switch.add') }}</h1>
            <p class="mb-2 text-muted-foreground">{{ $t('account_switch.add_message') }}</p>
          </template>
          <template v-else>
            <h1 class="heading-page">{{ $t('welcome_to_crow') }}</h1>
            <p class="mb-2 text-muted-foreground">
              {{ appConfig.auth.forge_login ? $t('login_oauth_message') : $t('login_sso_message') }}
            </p>
          </template>
          <div class="flex w-full flex-col gap-2">
            <Button
              v-if="showOidcButton"
              size="lg"
              class="h-auto min-h-11 w-full justify-center whitespace-normal py-2"
              :disabled="oidcLoading"
              @click="doOidcLogin"
            >
              <Icon v-if="oidcLoading" name="spinner" class="h-5 w-5 animate-spin" aria-hidden="true" />
              <span v-else class="min-w-0 text-center [overflow-wrap:anywhere]">{{
                $t('sign_in_with', { name: appConfig.auth.oidc.name })
              }}</span>
            </Button>
            <div
              v-if="showOidcButton && showLdapForm"
              class="flex items-center gap-2 w-full text-xs text-muted-foreground"
            >
              <span class="h-px flex-1 bg-border" />{{ $t('login_or') }}<span class="h-px flex-1 bg-border" />
            </div>
            <LdapLoginForm v-if="showLdapForm" :name="appConfig.auth.ldap.name" />
            <div
              v-if="(showOidcButton || showLdapForm) && showForgeButtons"
              class="flex items-center gap-2 w-full text-xs text-muted-foreground"
            >
              <span class="h-px flex-1 bg-border" />{{ $t('login_or') }}<span class="h-px flex-1 bg-border" />
            </div>
            <template v-if="showForgeButtons">
              <Button
                v-for="forge in displayedForges"
                :key="forge.id"
                :variant="onlySignInMethod ? 'default' : 'outline'"
                size="lg"
                class="h-auto min-h-11 w-full justify-center whitespace-normal py-2"
                :disabled="loading === forge.id"
                :aria-label="$t('sign_in_with', { name: forgeLabel(forge) })"
                @click="doLogin(forge.id)"
              >
                <Icon v-if="loading === forge.id" name="spinner" class="h-5 w-5 animate-spin" aria-hidden="true" />
                <span v-else class="flex min-w-0 items-center gap-2">
                  <!-- the forge artwork follows the page mode, so a filled button sets it on the page color -->
                  <span class="flex shrink-0" :class="{ 'bg-background p-0.5': onlySignInMethod }">
                    <Icon v-if="hasBuiltInIcon(forge)" :name="forge.type as IconNames" size="1.5rem" />
                    <img
                      v-else
                      :src="getFaviconUrl(forge)"
                      alt=""
                      class="h-6 w-6 shrink-0 object-contain"
                      :style="{ colorScheme: isDark ? 'dark' : 'light' }"
                      :data-forge-id="forge.id"
                      @error="onFaviconError($event)"
                    />
                  </span>
                  <span class="min-w-0 text-left [overflow-wrap:anywhere]">{{
                    $t('sign_in_with', { name: forgeLabel(forge) })
                  }}</span>
                </span>
              </Button>
            </template>
          </div>
          <!-- Logout link when linking a forge is mandatory -->
          <div v-if="isLinkingMode && isLinkRequired" class="mt-2">
            <a :href="`${appConfig.rootPath}/logout`" class="text-sm text-muted-foreground hover:underline">
              {{ $t('logout') }}
            </a>
          </div>
          <!-- Cancel link for linking mode -->
          <div v-else-if="isLinkingMode" class="mt-2">
            <router-link :to="{ name: 'user' }" class="text-sm text-muted-foreground hover:underline">
              {{ $t('cancel') }}
            </router-link>
          </div>
          <!-- Cancel link for add-account mode -->
          <div v-else-if="isAddAccountMode" class="mt-2">
            <router-link :to="{ name: 'home' }" class="text-sm text-muted-foreground hover:underline">
              {{ $t('cancel') }}
            </router-link>
          </div>
          <div
            v-if="errorMessage"
            role="alert"
            class="w-full text-destructive bg-[var(--tint-failure)] rounded-lg py-2 px-3 mt-2"
          >
            <span class="whitespace-pre-line">{{ errorMessage }}</span>
          </div>
        </div>
      </div>
    </div>
    <!-- A quiet brand panel beside the form on wide screens -->
    <div aria-hidden="true" class="relative hidden overflow-hidden border-l border-border bg-muted lg:block">
      <div class="login-dots absolute inset-0" />
      <component
        :is="isDark ? CrowLogo : CrowLogoDark"
        class="absolute top-1/2 left-1/2 size-28 -translate-x-1/2 -translate-y-1/2 opacity-90"
      />
    </div>
  </div>
</template>

<script lang="ts" setup>
import CrowLogoDark from '~/assets/logo-dark.svg?component';
import CrowLogo from '~/assets/logo.svg?component';
import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';
import LdapLoginForm from '~/components/login/LdapLoginForm.vue';
import { Button } from '~/components/ui/button';
import useApiClient from '~/compositions/useApiClient';
import useAuthentication from '~/compositions/useAuthentication';
import useConfig from '~/compositions/useConfig';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useTheme } from '~/compositions/useTheme';
import type { Forge } from '~/lib/api/types';
import { safeRedirectPath } from '~/lib/redirect';
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';

const route = useRoute();
const router = useRouter();
const authentication = useAuthentication();
const i18n = useI18n();
const apiClient = useApiClient();
const { theme } = useTheme();

const isDark = computed(() => theme.value === 'dark');

const appConfig = useConfig();
const oidcLoading = ref(false);

const forges = ref<Forge[]>([]);
const loading = ref<number | null>(null);

// Linking mode: when user wants to link an additional forge
const isLinkingMode = computed(() => route.query.link === 'true');
// Add-account mode: when a logged-in user wants to add another account for quick-switching
const isAddAccountMode = computed(() => route.query.add === 'true');
const isLinkRequired = computed(() => route.query.required === 'true');
const showForgeButtons = computed(() => appConfig.auth.forge_login || isLinkingMode.value);
const showOidcButton = computed(() => appConfig.auth.oidc.enabled && !isLinkingMode.value && !isAddAccountMode.value);
const showLdapForm = computed(() => appConfig.auth.ldap.enabled && !isLinkingMode.value && !isAddAccountMode.value);
const linkForgeId = computed(() => {
  const id = route.query.forge_id;
  return id ? Number(id) : null;
});

// Filter forges to show only the specific one when linking
const displayedForges = computed(() => {
  if (isLinkingMode.value && linkForgeId.value !== null) {
    return forges.value.filter((f) => f.id === linkForgeId.value);
  }
  return forges.value;
});
// A single way in is the page's one call to action, so it takes the primary button.
const onlySignInMethod = computed(
  () => !showOidcButton.value && !showLdapForm.value && displayedForges.value.length === 1,
);

// Track favicon extension state per forge
const faviconExts = ['svg', 'ico', 'png'] as const;
const faviconState = ref<Record<number, number>>({}); // forge.id -> ext index
const faviconUrlOverride = ref<Record<number, string>>({}); // forge.id -> custom favicon url

async function fetchFavicon(forge: Forge) {
  try {
    const url = new URL(forge.url);
    const paths = ['/favicon.svg', '/favicon.png', '/assets/img/favicon.svg', '/assets/img/favicon.png'];

    for (const path of paths) {
      const faviconUrl = `${url.origin}${path}`;
      const valid = await checkImageExists(faviconUrl);
      if (valid) {
        faviconUrlOverride.value[forge.id] = faviconUrl;
        return faviconUrl;
      }
    }
  } catch {
    // Ignore errors
  }
  return null;
}

// Check if an image URL exists by trying to load it
function checkImageExists(url: string): Promise<boolean> {
  return new Promise((resolve) => {
    const img = new Image();
    img.onload = () => resolve(true);
    img.onerror = () => resolve(false);
    img.src = url;
  });
}

function getFaviconUrl(forge: Forge) {
  // If we have an override from <head>, use it
  if (faviconUrlOverride.value[forge.id]) {
    return faviconUrlOverride.value[forge.id];
  }
  try {
    const url = new URL(forge.url);
    const extIdx = faviconState.value[forge.id] ?? 0;
    const ext = faviconExts[extIdx];
    return `${url.origin}/favicon.${ext}`;
  } catch {
    return '';
  }
}

async function ensureFavicon(forge: Forge) {
  if (!faviconUrlOverride.value[forge.id]) {
    await fetchFavicon(forge);
  }
}

function getHostFromUrl(forge: Forge) {
  if (!forge.url) {
    return forge.type.charAt(0).toUpperCase() + forge.type.slice(1);
  }
  const url = new URL(forge.url);
  return url.hostname;
}

const forgeTypeNames: Record<string, string> = {
  github: 'GitHub',
  gitlab: 'GitLab',
  gitea: 'Gitea',
  forgejo: 'Forgejo',
  bitbucket: 'Bitbucket',
  'bitbucket-dc': 'Bitbucket Datacenter',
};

// Names the forge itself, because a host alone does not say which account to use.
function forgeLabel(forge: Forge) {
  const name = forgeTypeNames[forge.type] ?? forge.type;
  const host = getHostFromUrl(forge);
  const isPublicForge = host.toLowerCase().includes(name.toLowerCase());
  return !forge.url || isPublicForge ? name : `${name} (${host})`;
}

function hasBuiltInIcon(forge: Forge) {
  // If we successfully fetched a favicon, use it instead of built-in icon
  if (faviconUrlOverride.value[forge.id]) {
    return false;
  }
  // Fall back to built-in icon if available
  const builtInForges = ['github', 'gitlab', 'gitea', 'forgejo', 'bitbucket', 'bitbucket-dc'];
  return builtInForges.includes(forge.type);
}

function doLogin(forgeId?: number) {
  loading.value = forgeId ?? null;
  const url = safeRedirectPath(route.query.url, appConfig.rootPath) ?? '';
  // Pass link=true when in linking mode, add_account=true when adding an account
  authentication.authenticate(url, forgeId, isLinkingMode.value, isAddAccountMode.value);
}

function doOidcLogin() {
  oidcLoading.value = true;
  const url = safeRedirectPath(route.query.url, appConfig.rootPath) ?? '';
  authentication.authenticateOIDC(url);
}

const authErrorMessages = {
  oauth_error: i18n.t('oauth_error'),
  internal_error: i18n.t('internal_error'),
  registration_closed: i18n.t('registration_closed'),
  access_denied: i18n.t('access_denied'),
  invalid_state: i18n.t('invalid_state'),
  org_access_denied: i18n.t('org_access_denied'),
  login_taken: i18n.t('login_taken'),
  oidc_error: i18n.t('oidc_error'),
  oidc_access_denied: i18n.t('oidc_access_denied'),
  ldap_access_denied: i18n.t('ldap.ldap_access_denied'),
  idp_login_taken: i18n.t('idp_login_taken'),
  idp_invalid_username: i18n.t('idp_invalid_username'),
  idp_missing_username: i18n.t('idp_missing_username'),
  forge_login_disabled: i18n.t('forge_login_disabled'),
  forge_token_expired: i18n.t('forge_token_expired'),
};

const errorMessage = ref<string>();

// Ensure favicon is checked on mount for all forges
onMounted(async () => {
  // In linking or add-account mode, stay on the page even if authenticated
  // (the user needs to authenticate with the additional forge/account)
  if (authentication.isAuthenticated && !isLinkingMode.value && !isAddAccountMode.value) {
    await router.replace({ name: 'home' });
    return;
  }

  forges.value = (await apiClient.getForges()) ?? [];

  // Remove the dummy placeholder for another forge login for UI testing
  // forges.value.push({
  //   id: 9999,
  //   type: 'gitea',
  //   url: 'https://codefloe.com',
  // });

  // Try to fetch favicons from <head> for all forges
  await Promise.all(forges.value.map(ensureFavicon));

  if (route.query.error) {
    const error = route.query.error as keyof typeof authErrorMessages;
    errorMessage.value = authErrorMessages[error] ?? error;
  }
});

function onFaviconError(event: Event) {
  const target = event.target as HTMLImageElement;
  const forgeId = Number(target.dataset.forgeId);
  // If we were using a <head> favicon, clear it and try fallback
  if (faviconUrlOverride.value[forgeId]) {
    delete faviconUrlOverride.value[forgeId];
    target.src = getFaviconUrl({ ...forges.value.find((f) => f.id === forgeId)! });
    return;
  }
  const currentIdx = faviconState.value[forgeId] ?? 0;
  if (currentIdx < faviconExts.length - 1) {
    faviconState.value[forgeId] = currentIdx + 1;
    // Force reload with new src
    target.src = getFaviconUrl({ ...forges.value.find((f) => f.id === forgeId)! });
  } else {
    target.style.display = 'none';
  }
}

useCrowTitle(computed(() => [i18n.t('login')]));
</script>

<style scoped>
/* A field of small squares in a light tint of the primary colour. */
.login-dots {
  background-color: color-mix(in oklab, var(--primary) 14%, transparent);
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='32' height='32'%3E%3Crect x='13' y='13' width='6' height='6'/%3E%3C/svg%3E");
  mask-size: 32px 32px;
}
</style>
