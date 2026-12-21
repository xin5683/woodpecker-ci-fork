<template>
  <NotFound v-if="missing" />
  <PageSkeleton v-else />
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import PageSkeleton from '~/components/layout/PageSkeleton.vue';
import useApiClient from '~/compositions/useApiClient';
import NotFound from '~/views/NotFound.vue';

const props = defineProps<{
  repoOwner: string;
  repoName: string;
}>();
const apiClient = useApiClient();
const route = useRoute();
const router = useRouter();

const missing = ref(false);

onMounted(async () => {
  const repo = await apiClient.lookupRepo(props.repoOwner, props.repoName, { silent: true }).catch(() => undefined);
  if (!repo?.id) {
    missing.value = true;
    return;
  }

  // {
  //   path: ':pipelineId',
  //   redirect: (route) => ({ name: 'repo-pipeline', params: route.params }),
  // },
  // {
  //   path: 'build/:pipelineId',
  //   redirect: (route) => ({ name: 'repo-pipeline', params: route.params }),
  //   children: [
  //     {
  //       path: ':procId?',
  //       redirect: (route) => ({ name: 'repo-pipeline', params: route.params }),
  //     },
  //     {
  //       path: 'changed-files',
  //       redirect: (route) => ({ name: 'repo-pipeline-changed-files', params: route.params }),
  //     },
  //     {
  //       path: 'config',
  //       redirect: (route) => ({ name: 'repo-pipeline-config', params: route.params }),
  //     },
  //   ],
  // },

  // TODO: support pipeline and build routes

  const path = route.path
    .replace(`/repos/${props.repoOwner}/${props.repoName}`, `/repos/${repo.id}`)
    .replace(`/${props.repoOwner}/${props.repoName}`, `/repos/${repo.id}`);

  await router.replace({ path });
});
</script>
