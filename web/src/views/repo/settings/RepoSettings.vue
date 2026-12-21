<template>
  <Scaffold enable-tabs :go-back="goBack">
    <template #breadcrumb>
      <PageBreadcrumb
        :items="[
          { label: repo.owner, to: { name: 'org', params: { orgId: repo.org_id } } },
          { label: repo.name, to: { name: 'repo' } },
        ]"
      />
    </template>
    <template #title>{{ $t('repo.settings.settings') }}</template>
    <template v-if="repoPermissions.admin">
      <Tab :to="{ name: 'repo-settings' }" :title="$t('repo.settings.general.general')" />
      <Tab :to="{ name: 'repo-settings-secrets' }" :title="$t('secrets.secrets')" />
      <Tab :to="{ name: 'repo-settings-registries' }" :title="$t('registries.registries')" />
      <Tab :to="{ name: 'repo-settings-crons' }" :title="$t('repo.settings.crons.crons')" />
      <Tab :to="{ name: 'repo-settings-caches' }" :title="$t('repo.settings.caches.caches')" />
      <Tab :to="{ name: 'repo-settings-badge' }" :title="$t('repo.settings.badge.badge')" />
      <Tab :to="{ name: 'repo-settings-notify-webhooks' }" :title="$t('notify_webhooks.title')" />
    </template>
    <Tab :to="{ name: 'repo-settings-notifications' }" :title="$t('repo.settings.notifications.notifications')" />

    <router-view />
  </Scaffold>
</template>

<script lang="ts" setup>
import { onMounted, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';

import PageBreadcrumb from '~/components/layout/scaffold/PageBreadcrumb.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import Tab from '~/components/layout/scaffold/Tab.vue';
import { requiredInject } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import { useRouteBack } from '~/compositions/useRouteBack';

defineProps<{
  repoId: string;
}>();

const notifications = useNotifications();
const route = useRoute();
const router = useRouter();
const i18n = useI18n();

const repoPermissions = requiredInject('repo-permissions');
const repo = requiredInject('repo');

async function guard() {
  if (route.name === 'repo-settings-notifications' && repoPermissions.value.pull) {
    return;
  }
  if (!repoPermissions.value.admin) {
    notifications.notify({
      title: i18n.t('notify_title_error'),
      type: 'error',
      text: i18n.t('repo.settings.notify_text_not_allowed'),
    });
    await router.replace({ name: 'home' });
  }
}

onMounted(guard);
watch(() => route.name, guard);

const goBack = useRouteBack({ name: 'repo' });
</script>
