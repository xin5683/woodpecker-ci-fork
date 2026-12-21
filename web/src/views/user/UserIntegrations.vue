<template>
  <Scaffold :description="$t('integrations.desc')">
    <template #title>
      {{ $t('integrations.title') }}
    </template>

    <template #headerActions>
      <div class="flex items-center gap-3 flex-wrap">
        <IntegrationDialog
          v-model:open="isDialogOpen"
          :integration="selectedIntegration"
          :is-saving="isSaving"
          :save-error="saveError"
          @save="saveIntegration"
          @cancel="handleDialogClose"
        >
          <template #trigger>
            <Button size="sm" @click="showAddIntegration">
              <Icon name="plus" class="mr-2 h-4 w-4" />
              {{ $t('integrations.add') }}
            </Button>
          </template>
        </IntegrationDialog>
      </div>
    </template>

    <div class="space-y-4">
      <IntegrationList
        :loading="loading"
        :error="error"
        :integrations="integrations"
        :is-deleting="isDeleting"
        :is-testing="isTesting"
        :current-user-id="user?.id ?? 0"
        :users-map="usersMap"
        :orgs-map="orgsMap"
        :repos-map="reposMap"
        @edit="editIntegration"
        @delete="deleteIntegration"
        @test="testIntegrationConnection"
        @retry="resetPage"
      >
        <template #empty-action>
          <Button size="sm" @click="showAddIntegration">{{ $t('integrations.add') }}</Button>
        </template>
      </IntegrationList>
    </div>
  </Scaffold>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import IntegrationDialog from '~/components/integrations/IntegrationDialog.vue';
import IntegrationList from '~/components/integrations/IntegrationList.vue';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import { Button } from '~/components/ui/button';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useAuthentication from '~/compositions/useAuthentication';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import useNotifications from '~/compositions/useNotifications';
import { usePagination } from '~/compositions/usePaginate';
import { announce } from '~/lib/announce';
import type { Integration, Org, Repo, User } from '~/lib/api/types';
import { cloneDeep } from 'lodash';
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

const emptyIntegration: Partial<Integration> = {
  name: '',
  type: 'vault',
  description: '',
  config: '',
  allowed_user_ids: [],
  allowed_org_ids: [],
  allowed_repo_ids: [],
  is_active: true,
};

const apiClient = useApiClient();
const notifications = useNotifications();
const { user } = useAuthentication();
const { t } = useI18n();

const isDialogOpen = ref(false);
const selectedIntegration = ref<Partial<Integration>>();
const saveError = ref<string>();

// Lookup data for displaying names in tooltips
const users = ref<User[]>([]);
const orgs = ref<Org[]>([]);
const repos = ref<Repo[]>([]);

// Create lookup maps for quick access
const usersMap = computed(() => new Map(users.value.map((u) => [u.id, u])));
const orgsMap = computed(() => new Map(orgs.value.map((o) => [o.id, o])));
const reposMap = computed(() => new Map(repos.value.map((r) => [r.id, r])));

onMounted(async () => {
  // Load lookup data in parallel
  const [usersData, orgsData, reposData] = await Promise.all([
    apiClient.getUsers(undefined, { silent: true }).catch(() => []),
    apiClient.getUserOrgs({ silent: true }).catch(() => []),
    apiClient.getActiveRepos({ silent: true }).catch(() => []),
  ]);
  users.value = usersData || [];
  orgs.value = orgsData || [];
  repos.value = reposData || [];
});

async function loadIntegrations(page: number) {
  return apiClient.getIntegrationList({ page });
}

const { resetPage, data: integrations, loading, error } = usePagination(loadIntegrations, () => true);

function notifyError(error: unknown) {
  const message = error instanceof Error ? error.message : String(error);
  notifications.notify({
    title: t('notify_title_error'),
    text: message,
    type: 'error',
  });
}

const { doSubmit: saveIntegration, isLoading: isSaving } = useAsyncAction(
  async (integrationData: Partial<Integration>) => {
    saveError.value = undefined;

    if (!integrationData) {
      throw new Error("Unexpected: Can't get integration data");
    }

    const isEditing = !!integrationData.id;

    try {
      if (isEditing) {
        await apiClient.updateIntegration(integrationData.id!, integrationData, { silent: true });
      } else {
        await apiClient.createIntegration(integrationData, { silent: true });
      }

      if (isEditing) {
        notifications.notify({ title: t('integrations.notify_saved'), type: 'success' });
      } else {
        announce(t('integrations.notify_created'));
      }

      isDialogOpen.value = false;
      selectedIntegration.value = undefined;
      await resetPage();
    } catch (error) {
      saveError.value = error instanceof Error ? error.message : String(error);
    }
  },
);

const { doSubmit: deleteIntegration, isLoading: isDeleting } = useAsyncAction(async (integration: Integration) => {
  try {
    await apiClient.deleteIntegration(integration.id);

    announce(t('integrations.notify_deleted'));

    await resetPage();
  } catch (error) {
    notifyError(error);
  }
});

const { doSubmit: testIntegrationConnection, isLoading: isTesting } = useAsyncAction(
  async (integration: Integration) => {
    try {
      await apiClient.testIntegration(integration.id);

      notifications.notify({ title: t('integrations.notify_test_success'), type: 'success' });
    } catch (error) {
      notifyError(error);
    }
  },
);

function editIntegration(integration: Integration) {
  saveError.value = undefined;
  selectedIntegration.value = cloneDeep(integration);
  isDialogOpen.value = true;
}

function showAddIntegration() {
  saveError.value = undefined;
  selectedIntegration.value = cloneDeep(emptyIntegration);
  isDialogOpen.value = true;
}

function handleDialogClose() {
  saveError.value = undefined;
  selectedIntegration.value = undefined;
  isDialogOpen.value = false;
}

useCrowTitle(computed(() => [t('integrations.title')]));
</script>
