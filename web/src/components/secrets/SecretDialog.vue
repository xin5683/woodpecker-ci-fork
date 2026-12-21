<template>
  <Dialog v-model:open="isOpen">
    <DialogTrigger v-if="showTrigger" as-child>
      <slot name="trigger">
        <Button size="sm">
          <Icon name="plus" class="mr-2 h-4 w-4" />
          {{ $t('secrets.add') }}
        </Button>
      </slot>
    </DialogTrigger>
    <FormDialogContent>
      <DialogHeader>
        <DialogTitle>{{ isEditing ? $t('secrets.edit') : $t('secrets.add') }}</DialogTitle>
        <DialogDescription>
          {{ isEditing ? $t('secrets.edit_description') : $t('secrets.add_description') }}
        </DialogDescription>
      </DialogHeader>

      <Form
        ref="formRef"
        v-slot="{ handleSubmit, values }"
        as=""
        keep-values
        :validation-schema="formSchema"
        :initial-values="initialValues"
        @invalid-submit="focusFirstInvalid"
      >
        <form
          id="secretForm"
          ref="formElement"
          class="space-y-4"
          novalidate
          @submit.prevent="
            (e) => {
              handleSubmit(e, onSubmit);
            }
          "
        >
          <div class="grid grid-cols-1 gap-4" :class="{ 'sm:grid-cols-2': showScope }">
            <!-- Name Field -->
            <FormField v-slot="{ componentField }" name="name" :validate-on-blur="false">
              <FormItem class="content-start">
                <FormLabel>{{ $t('secrets.name') }}</FormLabel>
                <FormControl>
                  <Input
                    type="text"
                    autocomplete="off"
                    class="font-mono"
                    :disabled="isEditing"
                    :name="componentField.name"
                    :model-value="componentField.modelValue"
                    @blur="componentField.onBlur"
                    @input="componentField.onInput"
                    @change="componentField.onChange"
                    @update:model-value="componentField['onUpdate:modelValue']"
                  />
                </FormControl>
                <FormDescription v-if="!isEditing" class="text-xs">{{ $t('secrets.name_hint') }}</FormDescription>
                <FormMessage />
              </FormItem>
            </FormField>

            <!-- Scope Selection -->
            <div v-if="showScope" class="grid content-start gap-2">
              <div class="flex items-center justify-between gap-3">
                <label class="text-sm font-medium leading-none">
                  {{ $t('secrets.scope.select_target') }}
                </label>
                <!-- Global Checkbox (secrets:write only) -->
                <TooltipProvider v-if="can('secrets:write')">
                  <Tooltip>
                    <TooltipTrigger as-child>
                      <label
                        for="scope-global"
                        class="flex shrink-0 cursor-pointer items-center gap-2 text-sm leading-none pointer-coarse:min-h-[40px]"
                      >
                        <Checkbox
                          id="scope-global"
                          :checked="isGlobal"
                          @update:checked="(v) => (isGlobal = v === true)"
                        />
                        {{ $t('scope.global') }}
                      </label>
                    </TooltipTrigger>
                    <TooltipContent class="max-w-lg">
                      <p class="font-medium">{{ $t('admin.settings.secrets.desc') }}</p>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
              <!-- Show disabled button when global is checked -->
              <Button v-if="isGlobal" variant="outline" disabled class="w-full justify-between font-normal">
                <span class="truncate text-muted-foreground">{{ $t('secrets.scope.global_selected') }}</span>
                <Icon name="chevron-down" class="ml-2 h-4 w-4 shrink-0 opacity-50" />
              </Button>
              <!-- Show interactive popover when global is not checked -->
              <Popover v-else v-model:open="comboboxOpen">
                <PopoverTrigger as-child>
                  <Button variant="outline" role="combobox" class="w-full justify-between font-normal">
                    <span v-if="selectedTargetDisplay" class="flex min-w-0 flex-1 items-center justify-between gap-2">
                      <span class="truncate">{{ selectedTargetDisplay }}</span>
                      <button
                        type="button"
                        class="h-4 w-4 shrink-0 opacity-50 hover:opacity-100 flex items-center justify-center"
                        @click.stop.prevent="clearSelection"
                      >
                        <Icon name="close" class="h-4 w-4" />
                      </button>
                    </span>
                    <span v-else class="truncate text-muted-foreground">{{ $t('secrets.scope.personal') }}</span>
                    <Icon name="chevron-down" class="ml-2 h-4 w-4 shrink-0 opacity-50" />
                  </Button>
                </PopoverTrigger>
                <PopoverContent class="w-[400px] max-w-[calc(100vw-2rem)] p-0" align="start">
                  <Command v-model:search-term="searchTerm">
                    <CommandInput :placeholder="$t('secrets.scope.search_target')" />
                    <CommandList>
                      <CommandEmpty>{{ $t('no_search_results') }}</CommandEmpty>
                      <!-- Organizations -->
                      <CommandGroup v-if="orgs.length > 0" :heading="$t('secrets.scope.organizations')">
                        <!-- Column headers when multi-forge -->
                        <div
                          v-if="showForgeInfo"
                          class="grid grid-cols-2 gap-2 px-2 py-1 text-xs text-muted-foreground border-b"
                        >
                          <span>{{ $t('name') }}</span>
                          <span>{{ $t('forge') }}</span>
                        </div>
                        <CommandItem
                          v-for="org in orgs"
                          :key="`org-${org.id}`"
                          :value="
                            showForgeInfo && getOrgForgeInfo(org)
                              ? `${org.name} ${getOrgForgeInfo(org)?.hostname}`
                              : org.name
                          "
                          @select="
                            () => {
                              selectedTarget = `org-${org.id}`;
                              comboboxOpen = false;
                            }
                          "
                        >
                          <div v-if="showForgeInfo" class="grid grid-cols-2 gap-2 w-full items-center">
                            <span class="truncate">{{ org.name }}</span>
                            <span
                              v-if="getOrgForgeInfo(org)"
                              class="flex items-center gap-1 text-xs text-muted-foreground"
                            >
                              <img
                                v-if="getOrgForgeInfo(org)?.customUrl"
                                :src="getOrgForgeInfo(org)?.customUrl!"
                                class="h-3 w-3 shrink-0"
                                alt=""
                              />
                              <Icon v-else :name="getOrgForgeInfo(org)?.icon || 'repo'" class="h-3 w-3 shrink-0" />
                              <span class="truncate">{{ getOrgForgeInfo(org)?.hostname }}</span>
                            </span>
                          </div>
                          <span v-else>{{ org.name }}</span>
                        </CommandItem>
                      </CommandGroup>
                      <!-- Repositories -->
                      <CommandGroup v-if="repos.length > 0" :heading="$t('secrets.scope.repositories')">
                        <!-- Column headers when multi-forge -->
                        <div
                          v-if="showForgeInfo"
                          class="grid grid-cols-2 gap-2 px-2 py-1 text-xs text-muted-foreground border-b"
                        >
                          <span>{{ $t('scope.repo') }}</span>
                          <span>{{ $t('forge') }}</span>
                        </div>
                        <CommandItem
                          v-for="repo in repos"
                          :key="`repo-${repo.id}`"
                          :value="
                            showForgeInfo && getRepoForgeInfo(repo)
                              ? `${repo.owner}/${repo.name} ${getRepoForgeInfo(repo)?.hostname}`
                              : `${repo.owner}/${repo.name}`
                          "
                          @select="
                            () => {
                              selectedTarget = `repo-${repo.id}`;
                              comboboxOpen = false;
                            }
                          "
                        >
                          <div v-if="showForgeInfo" class="grid grid-cols-2 gap-2 w-full items-center">
                            <span class="truncate">{{ `${repo.owner}/${repo.name}` }}</span>
                            <span
                              v-if="getRepoForgeInfo(repo)"
                              class="flex items-center gap-1 text-xs text-muted-foreground"
                            >
                              <img
                                v-if="getRepoForgeInfo(repo)?.customUrl"
                                :src="getRepoForgeInfo(repo)?.customUrl!"
                                class="h-3 w-3 shrink-0"
                                alt=""
                              />
                              <Icon v-else :name="getRepoForgeInfo(repo)?.icon || 'repo'" class="h-3 w-3 shrink-0" />
                              <span class="truncate">{{ getRepoForgeInfo(repo)?.hostname }}</span>
                            </span>
                          </div>
                          <span v-else>{{ `${repo.owner}/${repo.name}` }}</span>
                        </CommandItem>
                      </CommandGroup>
                    </CommandList>
                  </Command>
                </PopoverContent>
              </Popover>
            </div>
          </div>

          <!-- Value Field -->
          <FormField v-slot="{ componentField }" name="value" :validate-on-blur="false">
            <FormItem>
              <div class="flex items-center justify-between">
                <FormLabel>{{ $t('secrets.value') }}</FormLabel>
                <Button
                  v-if="isEditing && canViewAbbreviated"
                  type="button"
                  variant="ghost"
                  size="sm"
                  class="-my-1 h-6 px-2 text-xs"
                  :disabled="isLoadingAbbreviatedValue"
                  @click="toggleAbbreviatedValue"
                >
                  <Icon v-if="isLoadingAbbreviatedValue" name="spinner" class="h-4 w-4 animate-spin mr-2" />
                  <Icon v-else :name="showAbbreviatedValue ? 'ph:eye-slash' : 'ph:eye'" class="h-4 w-4 mr-2" />
                  {{ showAbbreviatedValue ? $t('secrets.hide_value') : $t('secrets.show_value') }}
                </Button>
              </div>
              <div class="relative">
                <FormControl>
                  <Textarea
                    :placeholder="
                      isEditing
                        ? showAbbreviatedValue && abbreviatedValue
                          ? abbreviatedValue
                          : $t('secrets.value_keep_placeholder')
                        : undefined
                    "
                    :name="componentField.name"
                    :model-value="componentField.modelValue"
                    :disabled="showAbbreviatedValue"
                    class="max-h-48 min-h-24 font-mono placeholder:font-sans"
                    :class="{ 'bg-muted dark:bg-muted': showAbbreviatedValue }"
                    @blur="componentField.onBlur"
                    @input="componentField.onInput"
                    @change="componentField.onChange"
                    @update:model-value="componentField['onUpdate:modelValue']"
                  />
                </FormControl>
                <div
                  v-if="showAbbreviatedValue && abbreviatedValue"
                  class="absolute inset-0 flex items-center justify-center pointer-events-none"
                >
                  <code class="text-sm font-mono bg-muted/50 px-2 py-1 rounded">{{ abbreviatedValue }}</code>
                </div>
              </div>
              <FormMessage />
            </FormItem>
          </FormField>

          <!-- Restrictions -->
          <FormSection
            v-model:open="restrictionsOpen"
            collapsible
            :title="$t('secrets.restrictions.title')"
            :summary="restrictionsSummary(values.events, values.images)"
          >
            <!-- Events Field -->
            <FormField v-slot="{ componentField }" name="events">
              <FormItem>
                <p id="secret-events-label" class="text-sm font-medium leading-none">
                  {{ $t('secrets.restrictions.events') }}
                </p>
                <FormControl>
                  <EventCheckboxGrid
                    id-prefix="event"
                    row-testid="secret-event-row"
                    aria-labelledby="secret-events-label"
                    :model-value="componentField.modelValue || []"
                    :options="secretEventsOptions"
                    @update:model-value="componentField['onUpdate:modelValue']"
                  />
                </FormControl>
                <FormMessage />
                <Alert
                  v-if="(componentField.modelValue || []).some(isPullRequestEvent)"
                  variant="destructive"
                  data-testid="secret-pr-warning"
                >
                  <Icon name="alert" class="h-4 w-4" />
                  <AlertDescription>
                    {{ $t('secrets.events.warning') }}
                  </AlertDescription>
                </Alert>
              </FormItem>
            </FormField>

            <!-- Images Field -->
            <FormField v-slot="{ componentField, value: imagesValue }" name="images">
              <FormItem>
                <FormLabel>{{ $t('secrets.restrictions.images') }}</FormLabel>
                <FormDescription class="text-xs">{{ $t('secrets.plugins.desc') }}</FormDescription>
                <div class="flex flex-col gap-2">
                  <!-- Existing images -->
                  <div v-for="(image, index) in imagesValue" :key="index" class="flex gap-2">
                    <Input :model-value="image" disabled class="font-mono" :aria-label="$t('secrets.plugins.images')" />
                    <TooltipProvider>
                      <Tooltip>
                        <TooltipTrigger as-child>
                          <Button
                            type="button"
                            size="icon"
                            variant="outline"
                            :aria-label="`${$t('copy')}: ${image}`"
                            @click="copy(image, image)"
                          >
                            <Icon :name="isCopied(image) ? 'ph:check' : 'ph:copy'" />
                          </Button>
                        </TooltipTrigger>
                        <TooltipContent>
                          <p>{{ isCopied(image) ? $t('copied') : $t('copy') }}</p>
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                    <Button
                      type="button"
                      size="icon"
                      variant="outline"
                      :aria-label="`${$t('delete')}: ${image}`"
                      @click="removeImage(index, componentField)"
                    >
                      <Icon name="trash" />
                    </Button>
                  </div>

                  <!-- Add new image -->
                  <div class="flex gap-2">
                    <FormControl>
                      <Input
                        v-model="newImage"
                        class="font-mono placeholder:font-sans"
                        :placeholder="$t('secrets.plugins.add_image')"
                        @keydown.enter.prevent="addImage(componentField)"
                      />
                    </FormControl>
                    <Button
                      type="button"
                      size="icon"
                      variant="outline"
                      :aria-label="$t('secrets.plugins.add_restriction')"
                      :title="$t('secrets.plugins.add_restriction')"
                      @click="addImage(componentField)"
                    >
                      <Icon name="plus" />
                    </Button>
                  </div>
                  <span class="sr-only" role="status">{{ imageAnnouncement }}</span>
                </div>
                <FormMessage />
              </FormItem>
            </FormField>
          </FormSection>

          <!-- Target Management (edit mode only) -->
          <SecretTargetManager
            v-if="isEditing && secret?.id"
            class="border-t pt-3"
            :secret-id="Number(secret.id)"
            :owner-name="getOwnerName()"
            :targets="secretTargets"
            :org-names="orgNameMap"
            :repo-names="repoNameMap"
            @add-target="handleAddTarget"
            @remove-target="handleRemoveTarget"
            @make-owner="handleMakeOwner"
          />

          <FormErrorAlert :error="formError" />

          <FormDialogFooter
            :saving="isSaving"
            :submit-label="isEditing ? $t('secrets.save') : $t('secrets.add')"
            @cancel="isOpen = false"
          />
        </form>
      </Form>
    </FormDialogContent>
    <DiscardChangesDialog v-model:open="confirmOpen" @discard="discard" />
  </Dialog>
</template>

<script lang="ts" setup>
import { toTypedSchema } from '@vee-validate/zod';
import { computed, nextTick, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import * as z from 'zod';

import Icon from '~/components/atomic/Icon.vue';
import SecretTargetManager from './SecretTargetManager.vue';
import EventCheckboxGrid from '~/components/form/EventCheckboxGrid.vue';
import FormDialogContent from '~/components/form/FormDialogContent.vue';
import FormDialogFooter from '~/components/form/FormDialogFooter.vue';
import FormSection from '~/components/form/FormSection.vue';
import DiscardChangesDialog from '~/components/layout/DiscardChangesDialog.vue';
import FormErrorAlert from '~/components/layout/FormErrorAlert.vue';
import { Alert, AlertDescription } from '~/components/ui/alert';
import { Button } from '~/components/ui/button';
import { Checkbox } from '~/components/ui/checkbox';
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '~/components/ui/command';
import { Popover, PopoverContent, PopoverTrigger } from '~/components/ui/popover';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';
import { Dialog, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '~/components/ui/dialog';
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '~/components/ui/form';
import { Input } from '~/components/ui/input';
import { Textarea } from '~/components/ui/textarea';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import useApiClient from '~/compositions/useApiClient';
import { useDirtyGuard } from '~/compositions/useDirtyGuard';
import usePermissions from '~/compositions/usePermissions';
import { useForges } from '~/compositions/useForges';
import useNotifications from '~/compositions/useNotifications';
import { apiFormError } from '~/lib/api/form-error';
import type { ApiFormError } from '~/lib/api/form-error';
import { WebhookEvents } from '~/lib/api/types';
import type { CheckboxOption } from '~/components/form/form.types';
import type { IconNames } from '~/components/atomic/Icon.types';
import type { Org, Repo, Secret, SecretTarget } from '~/lib/api/types';

const props = withDefaults(
  defineProps<{
    secret?: Partial<Secret>;
    isSaving?: boolean;
    /** The failed save, reported in the dialog rather than as a toast. */
    saveError?: unknown;
    open?: boolean;
    hideTrigger?: boolean;
    /**
     * Hide the scope picker and keep the scope of the passed secret. The repo,
     * org and admin settings views create secrets for exactly one scope.
     */
    lockScope?: boolean;
  }>(),
  {
    hideTrigger: false,
    lockScope: false,
  },
);

const emit = defineEmits<{
  (event: 'save', value: Partial<Secret>): void;
  (event: 'cancel'): void;
  (event: 'update:open', value: boolean): void;
}>();

const SECRET_NAME_REGEX = /^\S+$/;

const { t } = useI18n();
const apiClient = useApiClient();
// Global secrets and registries are managed with secrets:write.
const { can } = usePermissions();
const notifications = useNotifications();
const { forges, getForgeById } = useForges();

// Show forge info when multiple forges are configured
const showForgeInfo = computed(() => forges.value.length > 1);

// Helper to check if a string is a valid URL
function isValidUrl(str: string): boolean {
  try {
    return Boolean(new URL(str));
  } catch {
    return false;
  }
}

// Helper to get forge icon name from forge info
function getForgeIconName(forgeIcon?: string, forgeType?: string, forgeName?: string): IconNames {
  // Check for custom icon first
  if (forgeIcon && !isValidUrl(forgeIcon)) {
    const customIcon = forgeIcon.toLowerCase();
    const validIcons: Record<string, IconNames> = {
      codeberg: 'codeberg',
      codefloe: 'codefloe',
      github: 'github',
      gitlab: 'gitlab',
      gitea: 'gitea',
      forgejo: 'forgejo',
      bitbucket: 'bitbucket',
      repo: 'repo',
    };
    if (validIcons[customIcon]) {
      return validIcons[customIcon];
    }
  }

  // Check forgeName for special hosts
  if (forgeName) {
    const lowerName = forgeName.toLowerCase();
    if (lowerName.includes('codeberg')) return 'codeberg';
    if (lowerName.includes('codefloe')) return 'codefloe';
  }

  // Fall back to forge type
  const typeToIcon: Record<string, IconNames> = {
    github: 'github',
    gitlab: 'gitlab',
    gitea: 'gitea',
    forgejo: 'forgejo',
    bitbucket: 'bitbucket',
    'bitbucket-dc': 'bitbucket',
    addon: 'repo',
  };
  return typeToIcon[forgeType || ''] || 'repo';
}

// Helper to get custom icon URL if forge_icon is a URL
function getForgeCustomIconUrl(forgeIcon?: string): string | null {
  if (forgeIcon && isValidUrl(forgeIcon)) {
    return forgeIcon;
  }
  return null;
}

// Helper to get forge display info for an org
function getOrgForgeInfo(org: Org): { icon: IconNames; customUrl: string | null; hostname: string } | null {
  if (!showForgeInfo.value) return null;
  const forge = getForgeById(org.forge_id);
  if (!forge) return null;
  try {
    const url = new URL(forge.url);
    return {
      icon: getForgeIconName(forge.icon, forge.type, url.hostname),
      customUrl: getForgeCustomIconUrl(forge.icon),
      hostname: url.hostname,
    };
  } catch {
    return null;
  }
}

// Helper to get forge display info for a repo
function getRepoForgeInfo(repo: Repo): { icon: IconNames; customUrl: string | null; hostname: string } | null {
  if (!showForgeInfo.value) return null;
  const forge = getForgeById(repo.forge_id);
  if (!forge) return null;
  try {
    const url = new URL(forge.url);
    return {
      icon: getForgeIconName(forge.icon, forge.type, url.hostname),
      customUrl: getForgeCustomIconUrl(forge.icon),
      hostname: url.hostname,
    };
  } catch {
    return null;
  }
}

const showTrigger = computed(() => !props.hideTrigger);
const isEditing = computed(() => !!props.secret?.id);
const showScope = computed(() => !isEditing.value && !props.lockScope);

// Abbreviated value state
const showAbbreviatedValue = ref(false);
const abbreviatedValue = ref<string | null>(null);
const isLoadingAbbreviatedValue = ref(false);

// Permission check for viewing abbreviated values
// Users with write access can view abbreviated values
const canViewAbbreviated = computed(() => {
  if (!isEditing.value || !props.secret) return false;
  // The secret must exist (have an ID) to view its abbreviated value
  // Permission is checked server-side when fetching
  return true;
});
const newImage = ref('');
const imageAnnouncement = ref('');
const restrictionsOpen = ref(false);
const isGlobal = ref(false);
const secretTargets = ref<SecretTarget[]>([]);
const orgNameMap = ref<Record<number, string>>({});
const repoNameMap = ref<Record<number, string>>({});

const { isActive: isCopied, copy } = useActionFeedback();
const selectedTarget = ref<string>(''); // Format: "org-123" or "repo-456"
const comboboxOpen = ref(false);
const searchTerm = ref('');

type SecretField = 'name' | 'value' | 'images' | 'events';

const formRef = ref<InstanceType<typeof Form>>();
const formElement = ref<HTMLFormElement>();
const formError = ref<ApiFormError<SecretField>>();
const initialScope = ref('');
const scopeKey = computed(() => (isGlobal.value ? 'global' : selectedTarget.value));

function closeDialog() {
  emit('update:open', false);
  emit('cancel');
}

const { confirmOpen, requestClose, discard } = useDirtyGuard(
  () =>
    Boolean(formRef.value?.getMeta().dirty) ||
    newImage.value !== '' ||
    (!isEditing.value && scopeKey.value !== initialScope.value),
  closeDialog,
);

const isOpen = computed({
  get: () => props.open ?? false,
  set: (value) => {
    if (value) {
      emit('update:open', true);
    } else {
      requestClose();
    }
  },
});

async function focusFirstInvalid() {
  await nextTick();
  // A closed section cannot take focus, so an invalid field inside it opens the section first.
  const errors = formRef.value?.getErrors() as Partial<Record<SecretField, string>> | undefined;
  if (errors?.events || errors?.images) {
    restrictionsOpen.value = true;
    // The section stays hidden, and so unfocusable, until the frame after it opens.
    await new Promise(requestAnimationFrame);
  }
  formElement.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
}

watch(
  () => props.saveError,
  (saveFailure) => {
    formError.value = undefined;
    if (!saveFailure) return;

    const failure = apiFormError<SecretField>(
      saveFailure,
      {
        name: 'invalid secret name',
        value: 'invalid secret value',
        images: 'invalid secret image',
        events: 'invalid secret event',
      },
      'name',
    );
    if (failure.field) {
      formRef.value?.setFieldError(failure.field, failure.message);
      focusFirstInvalid();
    } else {
      formError.value = failure;
    }
  },
);

// Fetch repos and orgs
const repos = ref<Repo[]>([]);
const orgs = ref<Org[]>([]);

// Computed property to get the display name for selected target
const selectedTargetDisplay = computed(() => {
  if (!selectedTarget.value) return '';

  const [type, idStr] = selectedTarget.value.split('-');
  const id = Number.parseInt(idStr, 10);

  if (type === 'org') {
    const org = orgs.value.find((o) => o.id === id);
    return org ? org.name : '';
  } else if (type === 'repo') {
    const repo = repos.value.find((r) => r.id === id);
    return repo ? `${repo.owner}/${repo.name}` : '';
  }

  return '';
});

function clearSelection() {
  selectedTarget.value = '';
  searchTerm.value = '';
}

async function loadReposAndOrgs() {
  try {
    const [reposData, orgsData] = await Promise.all([
      apiClient.getActiveRepos({ silent: true }),
      apiClient.getUserOrgs({ silent: true }),
    ]);
    repos.value = reposData || [];
    orgs.value = orgsData || [];
  } catch {
    // Silent failure - orgs and repos will remain empty
  }
}

// Load data when dialog opens/closes
watch(
  [isOpen, () => props.secret],
  ([open]) => {
    if (open) {
      restrictionsOpen.value = hasRestrictions();
    }
  },
  { immediate: true },
);

watch(isOpen, (open) => {
  if (open && !isEditing.value && !props.lockScope) {
    loadReposAndOrgs();
    const secretWithScope = props.secret as any;
    isGlobal.value = secretWithScope?.scope_type === 'global';

    // Set selectedTarget based on scope_type
    if (secretWithScope?.scope_type === 'org' && secretWithScope?.org_id) {
      selectedTarget.value = `org-${secretWithScope.org_id}`;
    } else if (secretWithScope?.scope_type === 'repo' && secretWithScope?.repo_id) {
      selectedTarget.value = `repo-${secretWithScope.repo_id}`;
    } else {
      selectedTarget.value = '';
    }
    initialScope.value = scopeKey.value;
  } else if (open && isEditing.value) {
    loadTargets();
  } else if (!open) {
    // Reset state when dialog closes
    formError.value = undefined;
    confirmOpen.value = false;
    searchTerm.value = '';
    showAbbreviatedValue.value = false;
    abbreviatedValue.value = null;
    isLoadingAbbreviatedValue.value = false;
    secretTargets.value = [];
  }
});

// Clear selected target and close popover when global is checked
watch(isGlobal, (global) => {
  if (global) {
    selectedTarget.value = '';
    searchTerm.value = '';
    comboboxOpen.value = false;
  }
});

// Initial form values
const initialValues = computed(() => ({
  name: props.secret?.name || '',
  value: props.secret?.value || '',
  images: props.secret?.images || [],
  events: props.secret?.events || [WebhookEvents.Push],
}));

// Form schema with zod
const formSchema = computed(() => {
  const name = z.string().min(1, t('secrets.validation.name_required'));
  const value = z.string();
  return toTypedSchema(
    z.object({
      // An existing secret keeps its name and value unless they are changed here.
      name: isEditing.value ? name : name.regex(SECRET_NAME_REGEX, t('secrets.validation.name_format')),
      value: isEditing.value ? value.optional() : value.min(1, t('secrets.validation.value_required')),
      images: z.array(z.string()),
      events: z.array(z.nativeEnum(WebhookEvents)).min(1, t('secrets.validation.events_required')),
    }),
  );
});

// Webhook events options - computed for reactivity
const secretEventsOptions = computed<CheckboxOption[]>(() => [
  { value: WebhookEvents.Push, text: t('repo.pipeline.event.push') },
  { value: WebhookEvents.Tag, text: t('repo.pipeline.event.tag') },
  { value: WebhookEvents.Release, text: t('repo.pipeline.event.release') },
  { value: WebhookEvents.PullRequest, text: t('repo.pipeline.event.pr') },
  { value: WebhookEvents.Deploy, text: t('repo.pipeline.event.deploy') },
  { value: WebhookEvents.Cron, text: t('repo.pipeline.event.cron') },
  { value: WebhookEvents.Manual, text: t('repo.pipeline.event.manual') },
]);

// Push is what a new secret starts with, so only a change from that counts as a restriction worth showing.
function hasRestrictions(): boolean {
  const events = props.secret?.events ?? [WebhookEvents.Push];
  return Boolean(props.secret?.images?.length) || events.length !== 1 || events[0] !== WebhookEvents.Push;
}

function restrictionsSummary(events: string[] = [], images: string[] = []): string {
  const names = secretEventsOptions.value.filter((option) => events.includes(option.value)).map(({ text }) => text);
  const plugins = images.length
    ? t('secrets.restrictions.image_count', { count: images.length })
    : t('secrets.restrictions.any_image');
  return [names.join(', '), plugins].filter(Boolean).join(' · ');
}

function isPullRequestEvent(event: string): boolean {
  return event === WebhookEvents.PullRequest;
}

// Image management
function addImage(componentField: any) {
  if (!newImage.value) return;

  const currentImages = componentField.modelValue || [];
  componentField['onUpdate:modelValue']([...currentImages, newImage.value]);
  imageAnnouncement.value = t('secrets.plugins.restriction_added', { image: newImage.value });
  newImage.value = '';
}

function removeImage(index: string | number, componentField: any) {
  const currentImages = componentField.modelValue || [];
  const idx = typeof index === 'string' ? Number.parseInt(index, 10) : index;
  const newImages = currentImages.filter((_: string, i: number) => i !== idx);
  componentField['onUpdate:modelValue'](newImages);
}

// Toggle abbreviated value visibility
async function toggleAbbreviatedValue() {
  if (showAbbreviatedValue.value) {
    // Hide the value
    showAbbreviatedValue.value = false;
    return;
  }

  // Show the value - need to fetch it first if not already loaded
  if (abbreviatedValue.value) {
    showAbbreviatedValue.value = true;
    return;
  }

  isLoadingAbbreviatedValue.value = true;
  try {
    const secret = props.secret as any;
    let fetchedSecret;

    // Determine which API to call based on secret scope
    if (secret.repo_id) {
      fetchedSecret = await apiClient.getSecretAbbreviated(secret.repo_id, secret.name);
    } else if (secret.org_id) {
      fetchedSecret = await apiClient.getOrgSecretAbbreviated(secret.org_id, secret.name);
    } else {
      // Global secret
      fetchedSecret = await apiClient.getGlobalSecretAbbreviated(secret.name);
    }

    abbreviatedValue.value = fetchedSecret.value;
    showAbbreviatedValue.value = true;
  } catch {
    notifications.notify({
      title: t('notify_title_error'),
      text: t('secrets.error_viewing_value'),
      type: 'error',
    });
  } finally {
    isLoadingAbbreviatedValue.value = false;
  }
}

async function loadTargets() {
  if (!props.secret?.id) return;
  try {
    secretTargets.value = (await apiClient.getSecretTargets(Number(props.secret.id), { silent: true })) || [];
  } catch {
    // Silent failure
  }
}

function getOwnerName(): string {
  const secret = props.secret as any;
  if (secret?.repo_name) return secret.repo_name;
  if (secret?.org_name) return secret.org_name;
  return 'Global';
}

async function handleAddTarget(type: 'org' | 'repo', id: number) {
  try {
    await apiClient.createSecretTarget(Number(props.secret!.id!), {
      org_id: type === 'org' ? id : 0,
      repo_id: type === 'repo' ? id : 0,
    });
    await loadTargets();
  } catch (err: any) {
    notifications.notify({ title: t('notify_title_error'), text: err.message, type: 'error' });
  }
}

async function handleRemoveTarget(target: SecretTarget) {
  try {
    await apiClient.deleteSecretTarget(Number(props.secret!.id!), target.id);
    await loadTargets();
  } catch (err: any) {
    notifications.notify({ title: t('notify_title_error'), text: err.message, type: 'error' });
  }
}

async function handleMakeOwner(target: SecretTarget) {
  try {
    await apiClient.transferSecretOwner(Number(props.secret!.id!), {
      org_id: target.org_id,
      repo_id: target.repo_id,
      keep_as_target: true,
    });
    await loadTargets();
  } catch (err: any) {
    notifications.notify({ title: t('notify_title_error'), text: err.message, type: 'error' });
  }
}

// Form submission
function onSubmit(values: any) {
  formError.value = undefined;

  // Parse selectedTarget to get scope_type, org_id, and repo_id
  let scope_type: 'user' | 'org' | 'repo' | 'global' = 'user';
  let org_id: number | undefined;
  let repo_id: number | undefined;

  if (isGlobal.value) {
    scope_type = 'global';
  } else if (selectedTarget.value) {
    const [type, idStr] = selectedTarget.value.split('-');
    const id = Number.parseInt(idStr, 10);

    if (type === 'org') {
      scope_type = 'org';
      org_id = id;
    } else if (type === 'repo') {
      scope_type = 'repo';
      repo_id = id;
    }
  }

  const secretData: Partial<Secret> = {
    // Start with all properties from the original secret (scope_type, org_id, repo_id, etc.)
    ...props.secret,
    // Override with form values
    name: values.name,
    value: values.value || props.secret?.value || '',
    images: values.images || [],
    events: values.events || [],
    source: props.secret?.source || 'internal',
    // Add scope information (only when creating with a free choice of scope)
    ...(isEditing.value || props.lockScope
      ? {}
      : {
          scope_type,
          org_id,
          repo_id,
        }),
  };

  // Validation
  if (!secretData.name) {
    return;
  }

  // Note: If no target is selected and not global, the secret will be user-scoped (personal)

  emit('save', secretData);
}

// Watch for prop changes to reset form
watch(
  () => props.secret,
  () => {
    newImage.value = '';
  },
  { deep: true },
);
</script>
