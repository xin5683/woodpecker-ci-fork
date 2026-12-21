<template>
  <!-- Only a slow start gets this: the page skeleton is the loader otherwise. -->
  <div v-if="!i18nReady" class="flex h-full w-full items-center justify-center bg-background">
    <div class="splash-late flex flex-col items-center gap-4">
      <component :is="logoComponent" class="h-12 w-12 animate-pulse" />
      <div class="h-1 w-32 overflow-hidden rounded-full bg-muted">
        <div class="h-full w-1/2 animate-loading-bar bg-primary" />
      </div>
    </div>
  </div>

  <div v-else class="app flex h-full w-full flex-col bg-background text-foreground">
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-100 focus:rounded-md focus:bg-primary focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground"
      @click.prevent="focusMain"
    >
      {{ $t('skip_to_content') }}
    </a>
    <main v-if="blank" id="main-content" tabindex="-1" class="relative flex h-full w-full flex-col outline-none">
      <router-view v-slot="{ Component }" :key="$route.matched[0]?.path">
        <Transition name="fade" mode="out-in" :css="!viewTransitions">
          <component :is="Component" />
        </Transition>
      </router-view>
    </main>
    <div v-else class="flex h-full w-full">
      <SidebarProvider class="flex flex-1 overflow-hidden w-full">
        <AppSidebar class="hidden md:flex" />
        <SidebarInset class="flex flex-col overflow-y-auto overflow-x-hidden w-full">
          <!-- On a phone the sidebar is a drawer, so this bar carries the brand, the queue and the account. -->
          <header
            v-if="isPhoneLayout"
            class="sticky top-0 z-50 flex h-12 shrink-0 items-center gap-2 bg-background/95 backdrop-blur supports-backdrop-filter:bg-background/60 w-full"
          >
            <div class="flex items-center gap-2 w-full border-b">
              <div class="flex h-12 w-12 shrink-0 items-center justify-center">
                <SidebarTrigger />
              </div>

              <router-link
                :to="{ name: 'home' }"
                class="flex items-center gap-2 hover:opacity-80 transition-opacity"
                :aria-label="$t('repositories.title')"
              >
                <img :src="logoSrc" alt="" class="h-7 w-7" />
                <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                <span class="heading-section font-label">crow</span>
              </router-link>
              <div class="flex-1" />

              <!-- Right section: Actions and user menu -->
              <div class="flex items-center gap-1 px-2 overflow-visible pr">
                <!-- Active pipelines -->
                <ActivePipelines v-if="user" />

                <!-- Forge auth status warning -->
                <ForgeAuthStatus v-if="user" />

                <!-- Failing watched pipelines -->
                <WatchBell v-if="user" />

                <UserMenu />
              </div>
            </div>
          </header>

          <!-- Main content area with PipelineFeedSidebar -->
          <main id="main-content" tabindex="-1" class="relative flex flex-1 min-h-0 overflow-hidden outline-none">
            <router-view v-slot="{ Component }" :key="$route.matched[0]?.path">
              <Transition name="fade" mode="out-in" :css="!viewTransitions">
                <component :is="Component" />
              </Transition>
            </router-view>
            <PipelineFeedSidebar />
          </main>
        </SidebarInset>
      </SidebarProvider>
    </div>

    <div class="sr-only" role="status" aria-live="polite" aria-atomic="true" data-testid="route-announcer">
      {{ routeAnnouncement }}
    </div>
    <div class="sr-only" role="status" aria-live="polite" aria-atomic="true" data-testid="action-announcer">
      {{ announcement }}
    </div>

    <Toaster
      :position="toastPosition"
      :offset="{ top: '3.5rem' }"
      :mobile-offset="{ top: '3.5rem' }"
      expand
      theme="system"
      :close-button="true"
      close-button-position="top-right"
    />

    <LoadingOverlay />

    <!-- Global Command Palette and Dialogs -->
    <GlobalCommandPalette />
    <KeyboardShortcutsDialog />
    <AddSecretDialog />
    <AddRegistryDialog />
    <AddAgentDialog />
    <AddRepositoryDialog />
    <AddCronDialog />
  </div>

  <ChunkLoadError v-if="chunkLoadFailure" :href="chunkLoadFailure.href" :message="chunkLoadFailure.message" />
</template>

<script lang="ts" setup>
import 'vue-sonner/style.css';
import CrowLogoPng from '~/assets/logo-dark.png';
import CrowLogoSvg from '~/assets/logo-dark.svg?component';
import CrowLogoDarkPng from '~/assets/logo.png';
import CrowLogoDarkSvg from '~/assets/logo.svg?component';
import AddAgentDialog from '~/components/command-palette/AddAgentDialog.vue';
import AddCronDialog from '~/components/command-palette/AddCronDialog.vue';
import AddRegistryDialog from '~/components/command-palette/AddRegistryDialog.vue';
import AddRepositoryDialog from '~/components/command-palette/AddRepositoryDialog.vue';
import AddSecretDialog from '~/components/command-palette/AddSecretDialog.vue';
import GlobalCommandPalette from '~/components/command-palette/GlobalCommandPalette.vue';
import KeyboardShortcutsDialog from '~/components/keyboard-shortcuts/KeyboardShortcutsDialog.vue';
import AppSidebar from '~/components/layout/AppSidebar.vue';
import ActivePipelines from '~/components/layout/header/ActivePipelines.vue';
import ChunkLoadError from '~/components/layout/ChunkLoadError.vue';
import ForgeAuthStatus from '~/components/layout/header/ForgeAuthStatus.vue';
import UserMenu from '~/components/layout/header/UserMenu.vue';
import WatchBell from '~/components/layout/header/WatchBell.vue';
import LoadingOverlay from '~/components/layout/LoadingOverlay.vue';
import PipelineFeedSidebar from '~/components/pipeline-feed/PipelineFeedSidebar.vue';
import { SidebarInset, SidebarProvider, SidebarTrigger } from '~/components/ui/sidebar';
import { Toaster } from '~/components/ui/sonner';
import useApiClient from '~/compositions/useApiClient';
import useAuthentication from '~/compositions/useAuthentication';
import { i18nReady } from '~/compositions/useI18n';
import { is404Suppressed } from '~/compositions/useNotificationControl';
import useNotifications from '~/compositions/useNotifications';
import { useRouteFocus } from '~/compositions/useRouteFocus';
import { useTheme } from '~/compositions/useTheme';
import { announcement } from '~/lib/announce';
import { apiErrorTitle, cleanErrorMessage, failedWriteTitle, parseErrorMessage } from '~/lib/api/error-title';
import { chunkLoadFailure } from '~/lib/chunk-load';
import { installOpenStepListener } from '~/lib/pipeline-graph-window';
import { supportsViewTransitions } from '~/lib/route-view-transitions';
import { dismissAllToasts, notifyReadFailure } from '~/lib/toast-stack';
import { useMediaQuery } from '@vueuse/core';
import { computed, onBeforeUnmount, onMounted, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';

const route = useRoute();
// The router cross-fades pages itself where the browser can, so the CSS fade is only a fallback
const viewTransitions = supportsViewTransitions();
const apiClient = useApiClient();
const { notify } = useNotifications();
const i18n = useI18n();
const { isAuthenticated, user } = useAuthentication();
const { theme } = useTheme();

const isDark = computed(() => theme.value === 'dark');
// The sidebar takes the brand, queue and account from 48rem up, the same width its drawer gives way at.
const isPhoneLayout = useMediaQuery('(max-width: 47.99rem)');

// Select the appropriate logo based on theme
const logoSrc = computed(() => (isDark.value ? CrowLogoPng : CrowLogoDarkPng));
const logoComponent = computed(() => (isDark.value ? CrowLogoDarkSvg : CrowLogoSvg));

// Stale token notification debouncing state
let staleTokenNotificationShown = false;
let staleTokenNotificationTimeout: number | null = null;
let lastLoginTime = 0;

// Function to clear all notifications
const clearAllNotifications = () => {
  // Dismiss all toasts
  dismissAllToasts();
  // Reset stale token notification state immediately
  staleTokenNotificationShown = false;
  if (staleTokenNotificationTimeout) {
    clearTimeout(staleTokenNotificationTimeout);
    staleTokenNotificationTimeout = null;
  }
  // Mark the current time as login time to prevent immediate stale token notifications
  lastLoginTime = Date.now();
};

// Listen for clear notifications event (dispatched from router)
window.addEventListener('clearNotifications', clearAllNotifications);

function showFailure(method: string | undefined, show: () => void) {
  if (method === 'GET') {
    notifyReadFailure(show);
  } else {
    show();
  }
}

apiClient.setErrorHandler(
  async ({
    status,
    message = '',
    config,
  }: {
    status?: number;
    message?: string;
    config?: { method?: string; url?: string };
  }) => {
    const url = config?.url || '';

    if (status === 404) {
      // Skip 404 notification if temporarily suppressed (e.g., after deleting a resource)
      if (is404Suppressed()) {
        return;
      }
      const failedWrite = failedWriteTitle(config?.method, url, i18n.t);
      showFailure(config?.method, () =>
        notify(
          failedWrite
            ? { title: failedWrite, text: i18n.t('errors.not_found'), type: 'error', duration: -1 }
            : { title: i18n.t('errors.not_found'), type: 'error' },
        ),
      );
      return;
    }

    // Handle 401 errors - session invalidation is handled by the API client,
    // this just provides user feedback before redirect
    if (status === 401) {
      const errorText = parseErrorMessage(message.trim());

      // Check if this is a stale token error by looking for specific error messages
      const isStaleTokenError =
        errorText.includes('authorization has expired') ||
        errorText.includes('could not be refreshed') ||
        errorText.includes('token was already used') ||
        errorText.includes('unauthorized_client') ||
        errorText.includes('token expired and refresh token is not set') ||
        message.includes('TOKEN_REFRESH_FAILED');

      if (isStaleTokenError) {
        // Only show stale token error to the current authenticated user
        // This ensures that in a multi-user shared instance, only the affected user sees the message
        if (isAuthenticated) {
          // Don't show the error if we're on the login page or if we just logged in
          const currentPath = window.location.pathname;
          if (currentPath.includes('/login') || currentPath.includes('/authorize')) {
            return;
          }

          // Don't show stale token notifications immediately after login (within 5 seconds)
          const timeSinceLogin = Date.now() - lastLoginTime;
          if (timeSinceLogin < 5000) {
            return;
          }

          // Prevent multiple stale token notifications by debouncing
          if (staleTokenNotificationShown) {
            return;
          }

          staleTokenNotificationShown = true;

          // Clear any existing timeout
          if (staleTokenNotificationTimeout) {
            clearTimeout(staleTokenNotificationTimeout);
          }

          // Reset the flag after 10 seconds to allow future notifications
          staleTokenNotificationTimeout = window.setTimeout(() => {
            staleTokenNotificationShown = false;
            staleTokenNotificationTimeout = null;
          }, 10000);

          // Defer the notification to ensure Vue's render cycle has completed.
          // When all API calls fail with 401 during initial mount, vue-sonner's
          // Toaster component may not have finished mounting yet. Delaying ensures
          // the toast state change triggers a proper re-render.
          setTimeout(() => {
            showFailure(config?.method, () =>
              notify({
                title: i18n.t('notify_title_error'),
                text: `${i18n.t('stale_token_error')} <a href='/logout' class='text-primary underline'>${i18n.t('page_state.log_in_again')}</a>`,
                type: 'error',
                duration: 10000, // Show for 10 seconds
              }),
            );
          }, 500);
        }
        return;
      }

      // For other 401 errors (not stale token):
      // Don't show toast for anonymous users - Login button is already visible
      if (!isAuthenticated) {
        return;
      }
      // Show a generic authentication error for authenticated users
      notify({
        title: i18n.t('notify_title_error'),
        text: i18n.t('stale_token_error'),
        type: 'error',
        duration: 3000,
      });
      return;
    }

    // Only handle other errors for API endpoints
    if (!url.startsWith('/api/')) {
      return;
    }

    const errorText = cleanErrorMessage(message);

    showFailure(config?.method, () =>
      notify({
        title: failedWriteTitle(config?.method, url, i18n.t) ?? apiErrorTitle(status, i18n.t),
        text: status === 0 ? i18n.t('errors.network') : errorText || i18n.t('unknown_error'),
        type: 'error',
        duration: -1,
      }),
    );
  },
);

const blank = computed(() => route.meta.blank);
// A log fills the right of the page, and a phone's toasts span the width of its screen.
const isPhone = useMediaQuery('(max-width: 47.99rem)');
const toastPosition = computed(() => (isPhone.value ? 'top-center' : 'top-right'));

function focusMain() {
  document.getElementById('main-content')?.focus();
}

// The pop-out graph window asks this window to show a step.
const router = useRouter();
let removeOpenStepListener: (() => void) | undefined;
onMounted(() => {
  removeOpenStepListener = installOpenStepListener(router);
});
onBeforeUnmount(() => removeOpenStepListener?.());

const { announcement: routeAnnouncement, stop: stopRouteFocus } = useRouteFocus(router);
onBeforeUnmount(stopRouteFocus);

const { locale } = useI18n();
watch(
  locale,
  () => {
    document.documentElement.setAttribute('lang', locale.value);
  },
  { immediate: true },
);
</script>

<style scoped>
.app {
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
}

/*
 * Each top-level route remounts its router-view (see the key above), so the old page leaves
 * while the new one enters. The leaving page is taken out of the layout and fades out on top,
 * so the two never sit side by side and the new page does not jump when the old one goes.
 */
.fade-enter-active {
  transition:
    opacity 0.18s ease-out,
    transform 0.18s ease-out;
}
.fade-leave-active {
  position: absolute;
  inset: 0;
  z-index: 1;
  pointer-events: none;
  background-color: var(--background);
  transition: opacity 0.12s ease-in;
}
.fade-enter-from {
  opacity: 0;
  transform: translateY(4px);
}
.fade-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .fade-enter-active,
  .fade-leave-active {
    transition: none;
  }
  .fade-enter-from {
    transform: none;
  }
}

@keyframes loading-bar {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(200%);
  }
}

.animate-loading-bar {
  animation: loading-bar 1s ease-in-out infinite;
}
</style>
