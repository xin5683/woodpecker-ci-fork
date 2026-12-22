<template>
  <SettingsSections v-model="activeSection" :items="subTabs" :label="$t('repo.settings.general.general')">
    <form ref="form" class="grid gap-4" @submit.prevent="save">
      <SettingsPanel
        value="triggers"
        :title="$t('repo.settings.general.section_triggers')"
        :description="$t('repo.settings.general.section_triggers_desc')"
      >
        <div class="grid gap-3">
          <FormField v-slot="{ value, setValue }" name="allow_pr">
            <FormItem class="flex items-start justify-between gap-6 space-y-0">
              <div class="flex min-w-0 flex-col">
                <FormLabel class="font-medium">
                  {{ $t('repo.settings.general.allow_pr.allow') }}
                </FormLabel>
                <FormDescription>{{ $t('repo.settings.general.allow_pr.desc') }}</FormDescription>
              </div>
              <FormControl>
                <Switch class="mt-0.5" :model-value="value" @update:model-value="(v: boolean) => setValue(v)" />
              </FormControl>
            </FormItem>
          </FormField>

          <FormField v-if="values.allow_pr" v-slot="{ value, setValue }" name="skipped_pr_status" keep-value>
            <FormItem class="ml-7 flex items-start justify-between gap-6 space-y-0">
              <div class="flex min-w-0 flex-col">
                <FormLabel class="font-medium">
                  {{ $t('repo.settings.general.skipped_pr_status.allow') }}
                </FormLabel>
                <FormDescription>{{ $t('repo.settings.general.skipped_pr_status.desc') }}</FormDescription>
              </div>
              <FormControl>
                <Switch class="mt-0.5" :model-value="value" @update:model-value="(v: boolean) => setValue(v)" />
              </FormControl>
            </FormItem>
          </FormField>

          <FormField v-slot="{ value, setValue }" name="allow_manual">
            <FormItem class="flex items-start justify-between gap-6 space-y-0">
              <div class="flex min-w-0 flex-col">
                <FormLabel class="font-medium">
                  {{ $t('repo.settings.general.allow_manual.allow') }}
                </FormLabel>
                <FormDescription>{{ $t('repo.settings.general.allow_manual.desc') }}</FormDescription>
              </div>
              <FormControl>
                <Switch class="mt-0.5" :model-value="value" @update:model-value="(v: boolean) => setValue(v)" />
              </FormControl>
            </FormItem>
          </FormField>
        </div>
        <div class="grid gap-3">
          <FormField v-slot="{ value, setValue }" name="allow_deploy">
            <FormItem class="flex items-start justify-between gap-6 space-y-0">
              <div class="flex min-w-0 flex-col">
                <FormLabel class="font-medium">
                  {{ $t('repo.settings.general.allow_deploy.allow') }}
                </FormLabel>
                <FormDescription>{{ $t('repo.settings.general.allow_deploy.desc') }}</FormDescription>
              </div>
              <FormControl>
                <Switch class="mt-0.5" :model-value="value" @update:model-value="(v: boolean) => setValue(v)" />
              </FormControl>
            </FormItem>
          </FormField>

          <FormField v-if="values.allow_deploy" v-slot="{ value, handleChange }" name="deploy_team" keep-value>
            <FormItem class="ml-7">
              <FormLabel>{{ $t('repo.settings.general.deploy_team.team') }}</FormLabel>
              <FormControl>
                <Input
                  :model-value="value"
                  :placeholder="$t('repo.settings.general.deploy_team.placeholder')"
                  @update:model-value="handleChange"
                />
              </FormControl>
              <FormDescription>{{ $t('repo.settings.general.deploy_team.desc') }}</FormDescription>
            </FormItem>
          </FormField>
        </div>
      </SettingsPanel>

      <SettingsPanel
        value="execution"
        :title="$t('repo.settings.general.section_execution')"
        :description="$t('repo.settings.general.section_execution_desc')"
      >
        <div class="space-y-4">
          <FormField v-slot="{ value, handleChange }" name="config_file">
            <FormItem>
              <FormLabel>{{ $t('repo.settings.general.pipeline_path.path') }}</FormLabel>
              <FormControl>
                <Input
                  :model-value="value"
                  :placeholder="$t('repo.settings.general.pipeline_path.default_short')"
                  @update:model-value="handleChange"
                />
              </FormControl>
              <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
              <FormDescription>
                <i18n-t keypath="repo.settings.general.pipeline_path.desc">
                  <span class="code-box-inline">{{ $t('repo.settings.general.pipeline_path.desc_path_example') }}</span>
                  <span class="code-box-inline">/</span>
                </i18n-t>
              </FormDescription>
              <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
              <details class="text-sm text-muted-foreground">
                <summary class="cursor-pointer">
                  {{ $t('repo.settings.general.pipeline_path.default_order') }}
                </summary>
                <p class="mt-1">{{ $t('repo.settings.general.pipeline_path.default') }}</p>
              </details>
            </FormItem>
          </FormField>
          <FormField v-slot="{ value, handleChange }" name="timeout">
            <FormItem>
              <FormLabel>{{ $t('repo.settings.general.timeout.timeout') }}</FormLabel>
              <FormControl>
                <div class="flex items-center">
                  <NumberField :model-value="value" :min="0" class="max-w-[12rem]" @update:model-value="handleChange">
                    <NumberFieldContent>
                      <NumberFieldDecrement />
                      <NumberFieldInput :aria-label="$t('repo.settings.general.timeout.timeout')" />
                      <NumberFieldIncrement />
                    </NumberFieldContent>
                  </NumberField>
                  <span class="ml-4 text-sm text-muted-foreground">{{
                    $t('repo.settings.general.timeout.minutes')
                  }}</span>
                </div>
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>
        </div>
        <div class="grid gap-2">
          <label class="text-sm leading-none font-medium text-foreground">{{
            $t('repo.settings.general.cancel_prev.cancel')
          }}</label>
          <div v-for="option in cancelPreviousPipelineEventsOptions" :key="option.value" class="flex items-start gap-3">
            <Checkbox
              :id="`cancel-event-${option.value}`"
              :checked="values.cancel_previous_pipeline_events?.includes(option.value)"
              @update:checked="(v) => toggleCancelEvent(option.value, v === true)"
            />
            <div class="flex flex-col">
              <label :for="`cancel-event-${option.value}`" class="cursor-pointer text-sm font-normal">{{
                option.text
              }}</label>
              <p v-if="option.description" class="text-sm text-muted-foreground">{{ option.description }}</p>
            </div>
          </div>
          <p class="text-sm text-muted-foreground">{{ $t('repo.settings.general.cancel_prev.desc') }}</p>
        </div>
      </SettingsPanel>

      <SettingsPanel
        value="access"
        :title="$t('repo.settings.general.section_access')"
        :description="$t('repo.settings.general.section_access_desc')"
      >
        <FormField v-slot="{ value, handleChange }" name="visibility">
          <FormItem>
            <FormLabel>{{ $t('repo.visibility.visibility') }}</FormLabel>
            <FormControl>
              <RadioGroup :model-value="value" @update:model-value="handleChange">
                <label
                  v-for="option in projectVisibilityOptions"
                  :key="option.value"
                  class="flex cursor-pointer items-start gap-3"
                >
                  <RadioGroupItem :value="option.value" />
                  <div class="flex flex-col">
                    <span class="text-sm leading-none">{{ option.text }}</span>
                    <FormDescription v-if="option.description">{{ option.description }}</FormDescription>
                  </div>
                </label>
              </RadioGroup>
            </FormControl>
          </FormItem>
        </FormField>
        <FormField v-slot="{ value, handleChange }" name="require_approval">
          <FormItem>
            <FormLabel>{{ $t('require_approval.require_approval_for') }}</FormLabel>
            <FormControl>
              <RadioGroup :model-value="value" @update:model-value="handleChange">
                <label class="flex cursor-pointer items-start gap-3">
                  <RadioGroupItem :value="RepoRequireApproval.None" />
                  <div class="flex flex-col">
                    <span class="text-sm leading-none">{{ $t('require_approval.none') }}</span>
                    <FormDescription>{{ $t('require_approval.none_desc') }}</FormDescription>
                  </div>
                </label>
                <label class="flex cursor-pointer items-start gap-3">
                  <RadioGroupItem :value="RepoRequireApproval.Forks" />
                  <span class="text-sm leading-none">{{ $t('require_approval.forks') }}</span>
                </label>
                <label class="flex cursor-pointer items-start gap-3">
                  <RadioGroupItem :value="RepoRequireApproval.PullRequests" />
                  <span class="text-sm leading-none">{{ $t('require_approval.pull_requests') }}</span>
                </label>
                <label class="flex cursor-pointer items-start gap-3">
                  <RadioGroupItem :value="RepoRequireApproval.AllEvents" />
                  <span class="text-sm leading-none">{{ $t('require_approval.all_events') }}</span>
                </label>
              </RadioGroup>
            </FormControl>
            <FormDescription>{{ $t('require_approval.desc') }}</FormDescription>
          </FormItem>
        </FormField>
      </SettingsPanel>

      <SettingsPanel
        value="privileges"
        :title="$t('repo.settings.general.section_privileges')"
        :description="$t('repo.settings.general.section_privileges_desc')"
      >
        <div class="grid gap-2">
          <label class="text-sm leading-none font-medium text-foreground">{{
            $t('repo.settings.general.netrc_only_trusted.netrc_only_trusted')
          }}</label>
          <div class="flex flex-col gap-2">
            <div v-for="image in values.netrc_trusted" :key="image" class="flex items-center gap-2">
              <Input
                :model-value="image"
                disabled
                :aria-label="$t('repo.settings.general.netrc_only_trusted.netrc_only_trusted')"
              />
              <Button
                type="button"
                variant="outline"
                size="icon"
                :aria-label="$t('delete')"
                @click="removeImage(image)"
              >
                <Icon name="trash" />
              </Button>
            </div>

            <div class="flex items-center gap-2">
              <Input v-model="newImage" :aria-label="$t('add')" @keydown.enter.prevent="addNewImage" />
              <Button type="button" variant="outline" size="icon" :aria-label="$t('add')" @click="addNewImage">
                <Icon name="plus" />
              </Button>
            </div>
          </div>
          <p class="text-sm text-muted-foreground">{{ $t('repo.settings.general.netrc_only_trusted.desc') }}</p>
        </div>
        <div v-if="user?.admin" class="grid gap-3">
          <label class="text-sm leading-none font-medium text-foreground">{{
            $t('repo.settings.general.trusted.trusted')
          }}</label>

          <FormField v-slot="{ value, setValue }" name="trusted.network">
            <FormItem class="flex items-start justify-between gap-6 space-y-0">
              <div class="flex min-w-0 flex-col">
                <FormLabel class="font-medium">
                  {{ $t('repo.settings.general.trusted.network.network') }}
                </FormLabel>
                <FormDescription>{{ $t('repo.settings.general.trusted.network.desc') }}</FormDescription>
              </div>
              <FormControl>
                <Switch class="mt-0.5" :model-value="value" @update:model-value="(v: boolean) => setValue(v)" />
              </FormControl>
            </FormItem>
          </FormField>

          <FormField v-slot="{ value, setValue }" name="trusted.volumes">
            <FormItem class="flex items-start justify-between gap-6 space-y-0">
              <div class="flex min-w-0 flex-col">
                <FormLabel class="font-medium">
                  {{ $t('repo.settings.general.trusted.volumes.volumes') }}
                </FormLabel>
                <FormDescription>{{ $t('repo.settings.general.trusted.volumes.desc') }}</FormDescription>
              </div>
              <FormControl>
                <Switch class="mt-0.5" :model-value="value" @update:model-value="(v: boolean) => setValue(v)" />
              </FormControl>
            </FormItem>
          </FormField>

          <FormField v-slot="{ value, setValue }" name="trusted.security">
            <FormItem class="flex items-start justify-between gap-6 space-y-0">
              <div class="flex min-w-0 flex-col">
                <FormLabel class="font-medium">
                  {{ $t('repo.settings.general.trusted.security.security') }}
                </FormLabel>
                <FormDescription>
                  <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
                  <i18n-t keypath="repo.settings.general.trusted.security.desc">
                    <template #field><span class="code-box-inline">securityContext</span></template>
                  </i18n-t>
                  <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
                </FormDescription>
              </div>
              <FormControl>
                <Switch class="mt-0.5" :model-value="value" @update:model-value="(v: boolean) => setValue(v)" />
              </FormControl>
            </FormItem>
          </FormField>
        </div>
        <div v-if="repo.id_token_issuer" class="grid gap-2">
          <div class="flex items-center gap-1">
            <span class="text-sm leading-none font-medium text-foreground">
              {{ $t('repo.settings.general.id_token_issuer.title') }}
            </span>
            <DocsLink :topic="$t('repo.settings.general.id_token_issuer.title')" url="usage/id-tokens/" />
          </div>
          <div class="flex items-center gap-2">
            <code class="code-box-inline min-w-0 truncate" data-testid="id-token-issuer">{{
              repo.id_token_issuer
            }}</code>
            <Button
              type="button"
              variant="outline"
              size="sm"
              class="shrink-0 gap-2"
              @click="copyIssuer(repo.id_token_issuer ?? '')"
            >
              <Icon name="content-copy" size="1rem" />
              {{ isIssuerCopied() ? $t('copied') : $t('copy') }}
            </Button>
          </div>
          <p class="text-sm text-muted-foreground">{{ $t('repo.settings.general.id_token_issuer.desc') }}</p>
        </div>
      </SettingsPanel>

      <SettingsPanel
        value="retention"
        :title="$t('repo.settings.general.purge_logs.title')"
        :description="$t('repo.settings.general.purge_logs.desc')"
      >
        <FormField v-slot="{ value, handleChange }" name="logs_retention_mode">
          <FormItem>
            <FormLabel class="sr-only">{{ $t('repo.settings.general.purge_logs.mode') }}</FormLabel>
            <FormControl>
              <RadioGroup
                :model-value="value"
                @update:model-value="(mode) => selectRetentionMode(mode as LogRetentionMode, handleChange)"
              >
                <label
                  v-for="option in retentionModes"
                  :key="option.value"
                  class="flex cursor-pointer items-start gap-3"
                >
                  <RadioGroupItem :value="option.value" />
                  <div class="flex flex-col">
                    <span class="text-sm leading-none">{{ option.text }}</span>
                    <FormDescription>{{ option.description }}</FormDescription>
                  </div>
                </label>
              </RadioGroup>
            </FormControl>
          </FormItem>
        </FormField>

        <div
          v-if="retentionUsesAge(retentionMode) || retentionUsesCount(retentionMode)"
          class="grid gap-4 border-l-2 pl-4 sm:ml-1.5"
        >
          <FormField
            v-if="retentionUsesAge(retentionMode)"
            v-slot="{ value, handleChange }"
            name="logs_keep_age"
            keep-value
          >
            <FormItem>
              <FormLabel>{{ $t('repo.settings.general.purge_logs.age_field') }}</FormLabel>
              <div class="flex items-center gap-2">
                <FormControl>
                  <NumberField
                    :model-value="value"
                    :min="1"
                    :format-options="{ useGrouping: false }"
                    class="max-w-[12rem]"
                    @update:model-value="handleChange"
                  >
                    <NumberFieldContent>
                      <NumberFieldDecrement />
                      <NumberFieldInput :placeholder="String(DEFAULT_LOG_RETENTION_AGE_DAYS)" />
                      <NumberFieldIncrement />
                    </NumberFieldContent>
                  </NumberField>
                </FormControl>
                <FormField v-slot="{ value: unit, handleChange: changeUnit }" name="logs_keep_age_unit" keep-value>
                  <Select :model-value="unit" @update:model-value="changeUnit">
                    <SelectTrigger class="w-32" :aria-label="$t('repo.settings.general.purge_logs.age_unit')">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="m">{{ $t('repo.settings.general.purge_logs.unit_m') }}</SelectItem>
                      <SelectItem value="h">{{ $t('repo.settings.general.purge_logs.unit_h') }}</SelectItem>
                      <SelectItem value="d">{{ $t('repo.settings.general.purge_logs.unit_d') }}</SelectItem>
                    </SelectContent>
                  </Select>
                </FormField>
              </div>
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField
            v-if="retentionUsesCount(retentionMode)"
            v-slot="{ value, handleChange }"
            name="logs_keep_count"
            keep-value
          >
            <FormItem>
              <FormLabel>{{ $t('repo.settings.general.purge_logs.count_field') }}</FormLabel>
              <FormControl>
                <NumberField
                  :model-value="value"
                  :min="1"
                  :format-options="{ useGrouping: false }"
                  class="max-w-[12rem]"
                  @update:model-value="handleChange"
                >
                  <NumberFieldContent>
                    <NumberFieldDecrement />
                    <NumberFieldInput :placeholder="String(DEFAULT_LOG_RETENTION_COUNT)" />
                    <NumberFieldIncrement />
                  </NumberFieldContent>
                </NumberField>
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>
        </div>
      </SettingsPanel>

      <FormSaveBar
        class="mt-auto"
        hide-when-clean
        can-discard
        :dirty="isDirty"
        :count="dirtyFieldCount"
        :saved-count="savedCount"
        :error="saveError"
        @discard="discardEdits"
      >
        <Button type="submit" :disabled="isSaving">
          <Icon v-if="isSaving" name="spinner" class="size-4 animate-spin mr-2" />
          {{ $t('repo.settings.general.save') }}
        </Button>
      </FormSaveBar>
    </form>

    <SettingsPanel value="actions" :title="$t('repo.settings.actions.section')">
      <ActionsButtons />
    </SettingsPanel>

    <DiscardChangesDialog v-model:open="confirmOpen" @discard="discard" />
  </SettingsSections>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, useTemplateRef } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import { toTypedSchema } from '@vee-validate/zod';
import { useForm } from 'vee-validate';
import * as z from 'zod';

import { Checkbox } from '~/components/ui/checkbox';
import type { CheckboxOption, RadioOption } from '~/components/form/form.types';
import { Input } from '~/components/ui/input';
import { Button } from '~/components/ui/button';
import Icon from '~/components/atomic/Icon.vue';
import DocsLink from '~/components/atomic/DocsLink.vue';
import {
  NumberField,
  NumberFieldContent,
  NumberFieldDecrement,
  NumberFieldIncrement,
  NumberFieldInput,
} from '~/components/ui/number-field';
import { RadioGroup, RadioGroupItem } from '~/components/ui/radio-group';
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '~/components/ui/form';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select';
import DiscardChangesDialog from '~/components/layout/DiscardChangesDialog.vue';
import FormSaveBar from '~/components/layout/FormSaveBar.vue';
import SettingsPanel from '~/components/layout/SettingsPanel.vue';
import SettingsSections from '~/components/layout/SettingsSections.vue';
import { Switch } from '~/components/ui/switch';
import ActionsButtons from './ActionsButtons.vue';
import {
  DEFAULT_LOG_RETENTION_AGE_DAYS,
  DEFAULT_LOG_RETENTION_COUNT,
  parseLogRetention,
  retentionUsesAge,
  retentionUsesCount,
  resolveLogRetention,
} from './log-retention';
import type { LogRetentionMode } from './log-retention';
import useApiClient from '~/compositions/useApiClient';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import useAuthentication from '~/compositions/useAuthentication';
import { useRouteDirtyGuard } from '~/compositions/useDirtyGuard';
import { requiredInject } from '~/compositions/useInjectProvide';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { apiErrorMessage } from '~/lib/api/error-title';
import { RepoRequireApproval, RepoVisibility, WebhookEvents } from '~/lib/api/types';
import type { RepoSettings } from '~/lib/api/types';
import { useRepoStore } from '~/store/repos';

const FOCUSABLE = 'input, textarea';

const apiClient = useApiClient();
const { user } = useAuthentication();
const repoStore = useRepoStore();
const i18n = useI18n();

const route = useRoute();
const router = useRouter();

const repo = requiredInject('repo');
const { isActive: isIssuerCopied, copy: copyIssuer } = useActionFeedback();

// Define Zod schema for repo settings
const repoSettingsSchema = toTypedSchema(
  z
    .object({
      config_file: z.string(),
      timeout: z.number().min(0),
      visibility: z.nativeEnum(RepoVisibility),
      require_approval: z.nativeEnum(RepoRequireApproval),
      trusted: z.object({
        network: z.boolean(),
        volumes: z.boolean(),
        security: z.boolean(),
      }),
      allow_pr: z.boolean(),
      allow_deploy: z.boolean(),
      allow_manual: z.boolean(),
      skipped_pr_status: z.boolean(),
      deploy_team: z.string(),
      cancel_previous_pipeline_events: z.array(z.string()),
      logs_retention_mode: z.enum(['forever', 'age', 'count', 'age_and_count']),
      logs_keep_age: z.number().optional(),
      logs_keep_age_unit: z.enum(['m', 'h', 'd']),
      logs_keep_count: z.number().optional(),
      netrc_trusted: z.array(z.string()),
    })
    .superRefine((settings, context) => {
      if (retentionUsesAge(settings.logs_retention_mode) && !(settings.logs_keep_age && settings.logs_keep_age > 0)) {
        context.addIssue({
          code: 'custom',
          path: ['logs_keep_age'],
          message: i18n.t('repo.settings.general.purge_logs.age_required'),
        });
      }
      if (
        retentionUsesCount(settings.logs_retention_mode) &&
        !(settings.logs_keep_count && settings.logs_keep_count > 0)
      ) {
        context.addIssue({
          code: 'custom',
          path: ['logs_keep_count'],
          message: i18n.t('repo.settings.general.purge_logs.count_required'),
        });
      }
    }),
);

// Set up VeeValidate form
const { handleSubmit, resetForm, values, setFieldValue, meta, errors } = useForm({
  validationSchema: repoSettingsSchema,
  initialValues: {
    config_file: '',
    timeout: 0,
    visibility: RepoVisibility.Public,
    require_approval: RepoRequireApproval.None,
    trusted: {
      network: false,
      volumes: false,
      security: false,
    },
    allow_pr: false,
    allow_deploy: false,
    allow_manual: true,
    skipped_pr_status: false,
    deploy_team: '',
    cancel_previous_pipeline_events: [],
    logs_retention_mode: 'forever',
    logs_keep_age: undefined,
    logs_keep_age_unit: 'd',
    logs_keep_count: undefined,
    netrc_trusted: [],
  },
});

function loadRepoSettings() {
  const retention = parseLogRetention(repo.value.logs_keep_duration, repo.value.logs_keep_min);
  resetForm({
    values: {
      config_file: repo.value.config_file,
      timeout: repo.value.timeout,
      visibility: repo.value.visibility,
      require_approval: repo.value.require_approval,
      trusted: repo.value.trusted,
      allow_pr: repo.value.allow_pr,
      allow_deploy: repo.value.allow_deploy,
      allow_manual: repo.value.allow_manual,
      skipped_pr_status: repo.value.skipped_pr_status ?? false,
      deploy_team: repo.value.deploy_team || '',
      cancel_previous_pipeline_events: repo.value.cancel_previous_pipeline_events || [],
      logs_retention_mode: retention.mode,
      logs_keep_age: retention.age,
      logs_keep_age_unit: retention.unit,
      logs_keep_count: retention.count,
      netrc_trusted: repo.value.netrc_trusted || [],
    },
  });
}

async function loadRepo() {
  await repoStore.loadRepo(repo.value.id);
  loadRepoSettings();
}

const savedCount = ref(0);

const saveError = ref('');

const { doSubmit: saveRepoSettingsAction, isLoading: isSaving } = useAsyncAction(async (settings: RepoSettings) => {
  saveError.value = '';
  try {
    await apiClient.updateRepo(repo.value.id, settings, { silent: true });
  } catch (error) {
    saveError.value = apiErrorMessage(error, i18n.t);
    return;
  }
  await loadRepo();
  savedCount.value += 1;
});

// `handleSubmit` only fires after validation, so its callback receives the
// fully-populated, schema-typed values rather than the loosely-typed reactive
// `values` proxy — no blind `as RepoSettings` cast needed.
const saveRepoSettings = handleSubmit((validated) => {
  const settings: RepoSettings = {
    config_file: validated.config_file,
    timeout: validated.timeout,
    visibility: validated.visibility,
    require_approval: validated.require_approval,
    trusted: validated.trusted,
    allow_pr: validated.allow_pr,
    allow_deploy: validated.allow_deploy,
    allow_manual: validated.allow_manual,
    skipped_pr_status: validated.skipped_pr_status,
    deploy_team: validated.deploy_team,
    cancel_previous_pipeline_events: validated.cancel_previous_pipeline_events,
    ...resolveLogRetention(
      {
        mode: validated.logs_retention_mode,
        age: validated.logs_keep_age,
        unit: validated.logs_keep_age_unit,
        count: validated.logs_keep_count,
      },
      repo.value,
    ),
    netrc_trusted: validated.netrc_trusted,
  };
  saveRepoSettingsAction(settings);
}, showInvalidSection);

onMounted(() => {
  loadRepoSettings();
});

const projectVisibilityOptions: RadioOption[] = [
  {
    value: RepoVisibility.Public,
    text: i18n.t('repo.visibility.public.public'),
    description: i18n.t('repo.visibility.public.desc'),
  },
  {
    value: RepoVisibility.Internal,
    text: i18n.t('repo.visibility.internal.internal'),
    description: i18n.t('repo.visibility.internal.desc'),
  },
  {
    value: RepoVisibility.Private,
    text: i18n.t('repo.visibility.private.private'),
    description: i18n.t('repo.visibility.private.desc'),
  },
];

const retentionModes: { value: LogRetentionMode; text: string; description: string }[] = [
  {
    value: 'forever',
    text: i18n.t('repo.settings.general.purge_logs.forever'),
    description: i18n.t('repo.settings.general.purge_logs.forever_desc'),
  },
  {
    value: 'age',
    text: i18n.t('repo.settings.general.purge_logs.age'),
    description: i18n.t('repo.settings.general.purge_logs.age_desc'),
  },
  {
    value: 'count',
    text: i18n.t('repo.settings.general.purge_logs.count'),
    description: i18n.t('repo.settings.general.purge_logs.count_desc'),
  },
  {
    value: 'age_and_count',
    text: i18n.t('repo.settings.general.purge_logs.age_and_count'),
    description: i18n.t('repo.settings.general.purge_logs.age_and_count_desc'),
  },
];

const retentionMode = computed<LogRetentionMode>(() => values.logs_retention_mode ?? 'forever');

// Choosing a mode that needs a value fills in a sensible one, so the mode can be saved as it stands.
function selectRetentionMode(mode: LogRetentionMode, handleChange: (value: LogRetentionMode) => void) {
  handleChange(mode);
  if (retentionUsesAge(mode) && values.logs_keep_age === undefined) {
    setFieldValue('logs_keep_age', DEFAULT_LOG_RETENTION_AGE_DAYS);
    setFieldValue('logs_keep_age_unit', 'd');
  }
  if (retentionUsesCount(mode) && values.logs_keep_count === undefined) {
    setFieldValue('logs_keep_count', DEFAULT_LOG_RETENTION_COUNT);
  }
}

const cancelPreviousPipelineEventsOptions: CheckboxOption[] = [
  { value: WebhookEvents.Push, text: i18n.t('repo.pipeline.event.push') },
  { value: WebhookEvents.Tag, text: i18n.t('repo.pipeline.event.tag') },
  {
    value: WebhookEvents.PullRequest,
    text: i18n.t('repo.pipeline.event.pr'),
  },
  { value: WebhookEvents.Deploy, text: i18n.t('repo.pipeline.event.deploy') },
];

const newImage = ref('');
const isDirty = computed(() => meta.value.dirty || newImage.value !== '');
const { confirmOpen, discard } = useRouteDirtyGuard(() => isDirty.value);

function discardEdits() {
  saveError.value = '';
  newImage.value = '';
  loadRepoSettings();
}

function save() {
  addNewImage();
  saveRepoSettings();
}

function addNewImage() {
  if (!newImage.value) {
    return;
  }
  setFieldValue('netrc_trusted', [...(values.netrc_trusted || []), newImage.value]);
  newImage.value = '';
}
function removeImage(image: string) {
  setFieldValue(
    'netrc_trusted',
    (values.netrc_trusted || []).filter((i: string) => i !== image),
  );
}

function toggleCancelEvent(eventValue: string, checked: boolean) {
  if (checked) {
    if (!values.cancel_previous_pipeline_events?.includes(eventValue)) {
      setFieldValue('cancel_previous_pipeline_events', [...(values.cancel_previous_pipeline_events || []), eventValue]);
    }
  } else {
    setFieldValue(
      'cancel_previous_pipeline_events',
      values.cancel_previous_pipeline_events?.filter((e: string) => e !== eventValue) || [],
    );
  }
}

// All sections stay one form: a hidden sub tab keeps its fields mounted, so they are validated and saved with the rest.
const formSections = [
  {
    value: 'triggers',
    label: i18n.t('repo.settings.general.section_triggers'),
    fields: ['allow_pr', 'skipped_pr_status', 'allow_deploy', 'deploy_team', 'allow_manual'],
  },
  {
    value: 'execution',
    label: i18n.t('repo.settings.general.section_execution'),
    fields: ['config_file', 'timeout', 'cancel_previous_pipeline_events'],
  },
  {
    value: 'access',
    label: i18n.t('repo.settings.general.section_access'),
    fields: ['visibility', 'require_approval'],
  },
  {
    value: 'privileges',
    label: i18n.t('repo.settings.general.section_privileges'),
    fields: ['netrc_trusted', 'trusted'],
  },
  {
    value: 'retention',
    label: i18n.t('repo.settings.general.purge_logs.title'),
    fields: ['logs_retention_mode', 'logs_keep_age', 'logs_keep_age_unit', 'logs_keep_count'],
  },
] as const;
const actionsSection = { value: 'actions', label: i18n.t('repo.settings.actions.section') };
const sectionValues: string[] = [...formSections, actionsSection].map((section) => section.value);

const activeSection = computed({
  get: () => {
    const { section } = route.query;
    return typeof section === 'string' && sectionValues.includes(section) ? section : sectionValues[0];
  },
  set: (section) => void selectSection(section),
});

// The dirty guard ignores a move within one path, so this cannot prompt, and replacing keeps
// the back button on the page the user came from.
function selectSection(section: string) {
  return router.replace({
    query: { ...route.query, section: section === sectionValues[0] ? undefined : section },
  });
}

const invalidFields = computed(() => new Set(Object.keys(errors.value).map((path) => path.split('.')[0])));

function fieldIsDirty(field: (typeof formSections)[number]['fields'][number]) {
  return JSON.stringify(values[field]) !== JSON.stringify(meta.value.initialValues?.[field]);
}

function sectionIsDirty(section: (typeof formSections)[number]) {
  return section.fields.some(fieldIsDirty) || (section.value === 'privileges' && newImage.value !== '');
}

const dirtyFieldCount = computed(
  () => formSections.flatMap((section) => section.fields).filter(fieldIsDirty).length + (newImage.value ? 1 : 0),
);

const subTabs = computed(() => [
  ...formSections.map((section) => ({
    value: section.value,
    label: section.label,
    dirty: sectionIsDirty(section),
    invalid: section.fields.some((field) => invalidFields.value.has(field)),
  })),
  actionsSection,
]);

const form = useTemplateRef<HTMLFormElement>('form');

// A failed save can be about a field out of sight, so it goes to that field. The section in view
// comes first: if it has an error too, that is the one the user is looking at.
async function showInvalidSection({ errors: submitErrors }: { errors: Record<string, string | undefined> }) {
  const paths = Object.keys(submitErrors).map((path) => path.split('.')[0]);
  const invalid = formSections.filter((section) => section.fields.some((field) => paths.includes(field)));
  const target = invalid.find((section) => section.value === activeSection.value) ?? invalid[0];
  if (target === undefined) return;

  await selectSection(target.value);
  await new Promise(requestAnimationFrame);
  const panel = form.value?.querySelector<HTMLElement>(`[data-settings-section="${target.value}"]`);
  const field = panel?.querySelector<HTMLElement>('[aria-invalid="true"]');
  const control = field?.matches(FOCUSABLE) ? field : field?.querySelector<HTMLElement>(FOCUSABLE);
  (control ?? panel)?.focus();
}

useCrowTitle(computed(() => [i18n.t('repo.settings.general.project'), repo.value.full_name]));
</script>
