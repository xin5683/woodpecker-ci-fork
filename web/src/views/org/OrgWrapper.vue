<template>
  <NotFound
    v-if="notFound"
    :title="$t('not_found.org_title')"
    :description="$t('not_found.org_description')"
    :back-to="{ name: 'repos' }"
    :back-label="$t('not_found.back_repos')"
  />
  <Scaffold v-else-if="org && orgPermissions && route.meta.orgHeader">
    <template #title> {{ org.name }} </template>
    <template #headerActions>
      <IconButton
        v-if="orgPermissions.admin"
        :to="{ name: org.is_user ? 'user' : 'org-settings-secrets' }"
        :title="$t('settings')"
        icon="settings"
      />
    </template>
    <router-view />
  </Scaffold>
  <router-view v-else-if="org && orgPermissions" />
  <div v-else-if="loadError" class="w-full p-4">
    <ErrorState page :error="loadError" @retry="load" />
  </div>
  <PageSkeleton v-else />
</template>

<script lang="ts" setup>
import type { Ref } from 'vue';
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import IconButton from '~/components/atomic/IconButton.vue';
import ErrorState from '~/components/layout/ErrorState.vue';
import PageSkeleton from '~/components/layout/PageSkeleton.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import useApiClient from '~/compositions/useApiClient';
import { provide } from '~/compositions/useInjectProvide';
import { isNotFoundError } from '~/lib/api/error-title';
import type { Org, OrgPermissions } from '~/lib/api/types';
import NotFound from '~/views/NotFound.vue';

const props = defineProps<{
  orgId: string;
}>();

const orgId = computed(() => Number.parseInt(props.orgId, 10));
const apiClient = useApiClient();
const route = useRoute();
const router = useRouter();

const org = ref<Org>();
const orgPermissions = ref<OrgPermissions>();
provide('org', org as Ref<Org>); // can't be undefined because of v-if in template
provide('org-permissions', orgPermissions as Ref<OrgPermissions>); // can't be undefined because of v-if in template

const loadError = ref<unknown>();
const unknownOrg = ref(false);
const notFound = computed(() => unknownOrg.value || isNotFoundError(loadError.value));

async function load() {
  loadError.value = undefined;
  unknownOrg.value = false;
  try {
    // The deprecated `/<owner>` address lands here with a name instead of an id.
    if (Number.isNaN(orgId.value)) {
      const found = await apiClient.lookupOrg(props.orgId, { silent: true });
      await router.replace({ name: 'org', params: { orgId: found.id } });
      return;
    }
    const found = await apiClient.getOrg(orgId.value, { silent: true });
    // The API answers an unknown id with an empty body rather than a 404.
    if (!found?.id) {
      org.value = undefined;
      unknownOrg.value = true;
      return;
    }
    org.value = found;
    orgPermissions.value = await apiClient.getOrgPermissions(found.id, { silent: true });
  } catch (error) {
    org.value = undefined;
    loadError.value = error;
    unknownOrg.value = Number.isNaN(orgId.value);
  }
}

onMounted(load);
watch(orgId, load);
</script>
