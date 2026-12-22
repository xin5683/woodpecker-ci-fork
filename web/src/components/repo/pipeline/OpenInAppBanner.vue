<template>
  <div
    v-if="visible"
    class="mx-4 mt-3 mb-1 flex shrink-0 items-center gap-2 rounded-lg bg-primary py-1 text-primary-foreground pr-1 pl-3 md:mb-0"
    data-testid="open-in-app-banner"
  >
    <!-- The forwarding host must not learn the server's address, so the link sends no referrer. -->
    <a
      :href="appLink"
      referrerpolicy="no-referrer"
      class="flex min-h-10 min-w-0 flex-1 items-center gap-2 rounded-md text-sm font-medium outline-none hover:underline focus-visible:ring-2 focus-visible:ring-primary-foreground"
    >
      <Icon name="ph:device-mobile" class="size-5 shrink-0" />
      {{ $t('repo.pipeline.app_banner.open') }}
    </a>
    <IconButton icon="close" :title="$t('repo.pipeline.app_banner.dismiss')" @click="dismissed = true" />
  </div>
</template>

<script lang="ts" setup>
import { useStorage } from '@vueuse/core';
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import Icon from '~/components/atomic/Icon.vue';
import IconButton from '~/components/atomic/IconButton.vue';
import useConfig from '~/compositions/useConfig';
import { isIOS, wrapAppLink } from '~/lib/appLink';

const { appLinkBase, user } = useConfig();
const route = useRoute();
const router = useRouter();

const dismissed = useStorage('crow:app-banner-dismissed', false);

// The app opens links only for servers the user has an account on.
const visible = computed(() => appLinkBase !== '' && user !== null && isIOS() && !dismissed.value);

// Follows the route, so the app opens the selected step and log line.
const appLink = computed(() =>
  wrapAppLink(appLinkBase, new URL(router.resolve(route.fullPath).href, window.location.origin).href),
);
</script>
