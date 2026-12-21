<template>
  <NotifyWebhookSettings :scope="{ type: 'org', id: org.id }" />
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import NotifyWebhookSettings from '~/components/notify-webhook/NotifyWebhookSettings.vue';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { requiredInject } from '~/compositions/useInjectProvide';

const { t } = useI18n();
const org = requiredInject('org');

useCrowTitle(computed(() => [t('notify_webhooks.title'), org.value.name]));
</script>
