<template>
  <NotFound v-if="missing" :title="$t('not_found.org_title')" :description="$t('not_found.org_description')" />
  <PageSkeleton v-else />
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import PageSkeleton from '~/components/layout/PageSkeleton.vue';
import useApiClient from '~/compositions/useApiClient';
import NotFound from '~/views/NotFound.vue';

const props = defineProps<{
  orgName: string;
}>();
const apiClient = useApiClient();
const route = useRoute();
const router = useRouter();

const missing = ref(false);

onMounted(async () => {
  const org = await apiClient.lookupOrg(props.orgName, { silent: true }).catch(() => undefined);
  if (!org?.id) {
    missing.value = true;
    return;
  }

  const path = route.path.replace(`/org/${props.orgName}`, `/orgs/${org.id}`);

  await router.replace({ path });
});
</script>
