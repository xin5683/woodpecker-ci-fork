<template>
  <Scaffold v-if="org" enable-tabs :go-back="goBack">
    <template #breadcrumb><PageBreadcrumb :items="[{ label: org.name, to: { name: 'org' } }]" /></template>
    <template #title>{{ $t('org.settings.settings') }}</template>

    <Tab :to="{ name: 'org-settings-secrets' }" :title="$t('secrets.secrets')" />
    <Tab :to="{ name: 'org-settings-registries' }" :title="$t('registries.registries')" />
    <Tab :to="{ name: 'org-settings-caches' }" :title="$t('caches.org.title')" />
    <Tab :to="{ name: 'org-settings-notify-webhooks' }" :title="$t('notify_webhooks.title')" />
    <Tab
      v-if="useConfig().userRegisteredAgents"
      :to="{ name: 'org-settings-agents' }"
      :title="$t('admin.settings.agents.agents')"
    />
    <router-view />
  </Scaffold>
</template>

<script lang="ts" setup>
import { onMounted } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import PageBreadcrumb from '~/components/layout/scaffold/PageBreadcrumb.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import Tab from '~/components/layout/scaffold/Tab.vue';
import useConfig from '~/compositions/useConfig';
import { requiredInject } from '~/compositions/useInjectProvide';
import useNotifications from '~/compositions/useNotifications';
import { useRouteBack } from '~/compositions/useRouteBack';

const notifications = useNotifications();
const router = useRouter();
const i18n = useI18n();

const org = requiredInject('org');
const orgPermissions = requiredInject('org-permissions');

onMounted(async () => {
  if (!orgPermissions.value?.admin) {
    notifications.notify({
      title: i18n.t('notify_title_error'),
      type: 'error',
      text: i18n.t('org.settings.notify_text_not_allowed'),
    });
    await router.replace({ name: 'home' });
  }
});

const goBack = useRouteBack({ name: 'org' });
</script>
