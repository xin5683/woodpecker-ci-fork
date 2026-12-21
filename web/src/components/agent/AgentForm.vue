<template>
  <form @submit.prevent="$emit('save')">
    <InputField v-slot="{ id }" :label="$t('admin.settings.agents.name.name')">
      <Input :id="id" v-model="agent.name" :placeholder="$t('admin.settings.agents.name.placeholder')" required />
    </InputField>

    <InputField :label="$t('admin.settings.agents.no_schedule.name')">
      <Checkbox
        :model-value="agent.no_schedule || false"
        :label="$t('admin.settings.agents.no_schedule.placeholder')"
        @update:model-value="updateAgent({ no_schedule: $event })"
      />
    </InputField>

    <InputField v-slot="{ id }" :label="$t('admin.settings.agents.priority.priority')">
      <span class="text-muted-foreground">{{ $t('admin.settings.agents.priority.desc') }}</span>
      <Input
        :id="id"
        type="number"
        :model-value="agent.priority || 0"
        min="0"
        max="2147483647"
        @update:model-value="updateAgent({ priority: Number($event) })"
      />
    </InputField>

    <template v-if="isEditingAgent">
      <!-- The token is only present right after creation; other API responses never include it. -->
      <InputField v-if="agent.token" v-slot="{ id }" :label="$t('admin.settings.agents.token')">
        <div class="flex gap-2">
          <Input
            :id="id"
            :model-value="agent.token"
            :placeholder="$t('admin.settings.agents.token')"
            readonly
            class="font-mono text-xs"
          />
          <Button type="button" variant="outline" size="icon" :title="$t('copy')" @click="copyToken">
            <Icon :name="isCopied() ? 'ph:check' : 'ph:copy'" class="h-4 w-4" />
          </Button>
        </div>
      </InputField>

      <InputField v-slot="{ id }" :label="$t('admin.settings.agents.id')">
        <Input :id="id" :model-value="agent.id?.toString()" disabled />
      </InputField>

      <InputField v-slot="{ id }" :label="$t('admin.settings.agents.backend.backend')" :docs-url="backendDocsUrl">
        <Input :id="id" v-model="agent.backend" disabled />
      </InputField>

      <InputField v-slot="{ id }" :label="$t('admin.settings.agents.platform.platform')">
        <Input :id="id" v-model="agent.platform" disabled />
      </InputField>

      <InputField
        v-if="agent.custom_labels && Object.keys(agent.custom_labels).length > 0"
        v-slot="{ id }"
        :label="$t('admin.settings.agents.custom_labels.custom_labels')"
      >
        <span class="text-muted-foreground">{{ $t('admin.settings.agents.custom_labels.desc') }}</span>
        <Input :id="id" :model-value="formatCustomLabels(agent.custom_labels)" disabled />
      </InputField>

      <InputField
        v-slot="{ id }"
        :label="$t('admin.settings.agents.capacity.capacity')"
        docs-url="configuration/agent/#parallel-workflows"
      >
        <span class="text-muted-foreground">{{ $t('admin.settings.agents.capacity.desc') }}</span>
        <Input :id="id" :model-value="agent.capacity?.toString()" disabled />
      </InputField>

      <InputField v-slot="{ id }" :label="$t('admin.settings.agents.version.label')">
        <Input :id="id" :model-value="agent.version" disabled />
      </InputField>

      <InputField v-slot="{ id }" :label="$t('admin.settings.agents.last_contact.last_contact')">
        <Input
          :id="id"
          :model-value="
            agent.last_contact ? date.timeAgo(agent.last_contact * 1000) : $t('admin.settings.agents.never')
          "
          disabled
        />
      </InputField>
    </template>

    <FormErrorAlert :error="saveError" />

    <div class="flex gap-2">
      <Button type="button" variant="outline" :disabled="isSaving" @click="$emit('cancel')">{{ $t('cancel') }}</Button>
      <Button type="submit" class="relative" :disabled="isSaving">
        <Icon v-if="isSaving" name="spinner" class="size-5 animate-spin" />
        <template v-else>{{
          isEditingAgent ? $t('admin.settings.agents.save') : $t('admin.settings.agents.add')
        }}</template>
      </Button>
    </div>
  </form>
</template>

<script lang="ts" setup>
import { computed } from 'vue';

import Icon from '~/components/atomic/Icon.vue';
import Checkbox from '~/components/form/Checkbox.vue';
import InputField from '~/components/form/InputField.vue';
import FormErrorAlert from '~/components/layout/FormErrorAlert.vue';
import { Button } from '~/components/ui/button';
import { Input } from '~/components/ui/input';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import { useDate } from '~/compositions/useDate';
import type { Agent, AgentWithToken } from '~/lib/api/types';

const props = defineProps<{
  modelValue: Partial<AgentWithToken>;
  isEditingAgent: boolean;
  isSaving: boolean;
  saveError?: unknown;
}>();

const emit = defineEmits<{
  (e: 'update:modelValue', value: Partial<AgentWithToken>): void;
  (e: 'save'): void;
  (e: 'cancel'): void;
}>();

const date = useDate();
const { isActive: isCopied, copy } = useActionFeedback();

const agent = computed({
  get: () => props.modelValue,
  set: (value) => emit('update:modelValue', value),
});

async function copyToken() {
  if (!agent.value.token) return;

  await copy(agent.value.token);
}

// The page of each backend that has one. Written out in full so that
// `docs-links.spec.ts` can check every target against the docs.
const backendDocsUrls: Record<string, string> = {
  docker: 'https://docs.crowci.com/dev/configuration/env-vars/backend-docker/',
  hyperv: 'https://docs.crowci.com/dev/configuration/env-vars/backend-hyperv/',
  kubernetes: 'https://docs.crowci.com/dev/configuration/env-vars/backend-kubernetes/',
  local: 'https://docs.crowci.com/dev/configuration/env-vars/backend-local/',
  podman: 'https://docs.crowci.com/dev/configuration/env-vars/backend-podman/',
  tart: 'https://docs.crowci.com/dev/configuration/env-vars/backend-tart/',
};
// Where an agent that reports another backend, or none yet, is sent instead.
const backendsDocsUrl = 'https://docs.crowci.com/dev/configuration/server/#backends';

const backendDocsUrl = computed(() => backendDocsUrls[agent.value.backend?.toLowerCase() ?? ''] ?? backendsDocsUrl);

function updateAgent(newValues: Partial<Agent>) {
  emit('update:modelValue', { ...agent.value, ...newValues });
}

function formatCustomLabels(labels: Record<string, string>): string {
  return Object.entries(labels)
    .map(([key, value]) => `${key}=${value}`)
    .join(', ');
}
</script>
