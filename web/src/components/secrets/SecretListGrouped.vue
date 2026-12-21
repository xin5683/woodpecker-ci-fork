<template>
  <div class="space-y-3 text-foreground">
    <div class="space-y-4">
      <ListToolbar
        :disabled="!!error && !secrets?.length"
        :search="searchTerm"
        :filter-count="selectedScopeLabelsCount + selectedOwners.length + selectedForges.length"
        @update:search="$emit('update:searchTerm', $event)"
        @clear-filters="clearToolbarFilters"
      >
        <template v-if="showScopeFilter || showOwnerFilter || showForgeFilter" #filters>
          <!-- Scope Filter -->
          <Popover v-if="showScopeFilter" :modal="false">
            <PopoverTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(selectedScopeLabelsCount > 0)">
                <Icon name="filter" class="mr-2 h-4 w-4" />
                {{ $t('scope_type') }}
                <template v-if="selectedScopeLabelsCount > 0">
                  <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                  <span class="mx-2" aria-hidden="true">|</span>
                  <Badge variant="secondary" class="rounded-sm px-1 font-normal">
                    {{ selectedScopeLabelsCount }}
                  </Badge>
                </template>
              </Button>
            </PopoverTrigger>
            <PopoverContent class="w-[220px] p-0" align="start">
              <Command>
                <CommandInput :placeholder="$t('search')" />
                <CommandList>
                  <CommandEmpty>{{ $t('no_search_results') }}</CommandEmpty>
                  <CommandGroup>
                    <CommandItem
                      v-for="label in uniqueScopes"
                      :key="label"
                      :value="label"
                      @select="toggleScopeLabel(label, !selectedScopeLabels.includes(label))"
                    >
                      <Checkbox :checked="selectedScopeLabels.includes(label)" class="mr-2" />
                      {{ label }}
                    </CommandItem>
                  </CommandGroup>
                  <template v-if="selectedScopes.length > 0">
                    <CommandSeparator />
                    <CommandGroup>
                      <CommandItem :value="$t('clear_filters')" @select="clearScopeFilters">
                        {{ $t('clear_filters') }}
                      </CommandItem>
                    </CommandGroup>
                  </template>
                </CommandList>
              </Command>
            </PopoverContent>
          </Popover>

          <!-- Owner Filter -->
          <Popover v-if="showOwnerFilter" :modal="false">
            <PopoverTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(selectedOwners.length > 0)">
                <Icon name="filter" class="mr-2 h-4 w-4" />
                {{ $t('owner') }}
                <template v-if="selectedOwners.length > 0">
                  <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                  <span class="mx-2" aria-hidden="true">|</span>
                  <Badge variant="secondary" class="rounded-sm px-1 font-normal">
                    {{ selectedOwners.length }}
                  </Badge>
                </template>
              </Button>
            </PopoverTrigger>
            <PopoverContent class="w-[240px] p-0" align="start">
              <Command>
                <CommandInput :placeholder="$t('search')" />
                <CommandList>
                  <CommandEmpty>{{ $t('no_search_results') }}</CommandEmpty>
                  <CommandGroup>
                    <CommandItem
                      v-for="owner in uniqueOwners"
                      :key="owner"
                      :value="owner"
                      @select="toggleOwnerFilter(owner, !selectedOwners.includes(owner))"
                    >
                      <Checkbox :checked="selectedOwners.includes(owner)" class="mr-2" />
                      <span class="truncate">{{ owner }}</span>
                    </CommandItem>
                  </CommandGroup>
                  <template v-if="selectedOwners.length > 0">
                    <CommandSeparator />
                    <CommandGroup>
                      <CommandItem :value="$t('clear_filters')" @select="clearOwnerFilters">
                        {{ $t('clear_filters') }}
                      </CommandItem>
                    </CommandGroup>
                  </template>
                </CommandList>
              </Command>
            </PopoverContent>
          </Popover>

          <!-- Forge Filter (only shown when multiple forges configured) -->
          <Popover v-if="showForgeFilter" :modal="false">
            <PopoverTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(selectedForges.length > 0)">
                <Icon name="filter" class="mr-2 h-4 w-4" />
                {{ $t('forge') }}
                <template v-if="selectedForges.length > 0">
                  <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                  <span class="mx-2" aria-hidden="true">|</span>
                  <Badge variant="secondary" class="rounded-sm px-1 font-normal">
                    {{ selectedForges.length }}
                  </Badge>
                </template>
              </Button>
            </PopoverTrigger>
            <PopoverContent class="w-[240px] p-0" align="start">
              <Command>
                <CommandInput :placeholder="$t('search')" />
                <CommandList>
                  <CommandEmpty>{{ $t('no_search_results') }}</CommandEmpty>
                  <CommandGroup>
                    <CommandItem
                      v-for="forge in uniqueForgeNames"
                      :key="forge"
                      :value="forge"
                      @select="toggleForgeFilter(forge, !selectedForges.includes(forge))"
                    >
                      <Checkbox :checked="selectedForges.includes(forge)" class="mr-2" />
                      <Icon :name="getForgeIconForName(forge)" class="h-4 w-4 text-muted-foreground" />
                      <span class="truncate">{{ forge }}</span>
                    </CommandItem>
                  </CommandGroup>
                  <template v-if="selectedForges.length > 0">
                    <CommandSeparator />
                    <CommandGroup>
                      <CommandItem :value="$t('clear_filters')" @select="clearForgeFilters">
                        {{ $t('clear_filters') }}
                      </CommandItem>
                    </CommandGroup>
                  </template>
                </CommandList>
              </Command>
            </PopoverContent>
          </Popover>
        </template>
        <template #view>
          <ColumnsMenu :columns="columnToggles(table)" />
        </template>
        <template v-if="table.getFilteredSelectedRowModel().rows.length > 0" #actions>
          <span class="text-sm text-muted-foreground">
            {{ table.getFilteredSelectedRowModel().rows.length }} {{ $t('selected') }}
          </span>
          <Button variant="destructive" size="sm" @click="handleBulkDelete">
            <Icon name="trash" class="h-4 w-4 mr-2" />
            {{ $t('delete') }}
          </Button>
        </template>
      </ListToolbar>

      <!-- Table -->
      <PageState
        :loading="loading"
        :error="error"
        :empty="!secrets?.length"
        :error-title="$t('secrets.load_failed')"
        @retry="$emit('retry')"
      >
        <template #empty>
          <ZeroResults v-if="filtering" @clear="clearSearchAndFilters" />
          <EmptyState v-else icon="secret" :title="$t('secrets.none')"><slot name="empty-action" /></EmptyState>
        </template>
        <div class="rounded-md border">
          <Table stacked compact>
            <TableHeader>
              <TableRow v-for="headerGroup in table.getHeaderGroups()" :key="headerGroup.id">
                <TableHead
                  v-for="header in headerGroup.headers"
                  :key="header.id"
                  :sorted="header.column.getIsSorted()"
                  :style="{
                    width: `${header.getSize()}px`,
                    minWidth: `${header.column.columnDef.minSize || header.getSize()}px`,
                    position: 'relative',
                  }"
                  :class="{ 'pr-3': header.column.getCanResize() }"
                >
                  <div :class="{ 'overflow-hidden pr-2': header.column.getCanResize() }">
                    <FlexRender
                      v-if="!header.isPlaceholder"
                      :render="header.column.columnDef.header"
                      :props="header.getContext()"
                    />
                  </div>
                  <TableResizeHandle
                    v-if="header.column.getCanResize()"
                    :active="header.column.getIsResizing()"
                    v-on="{ mousedown: header.getResizeHandler(), touchstart: header.getResizeHandler() }"
                  />
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <template v-if="table.getRowModel().rows?.length">
                <TableRow
                  v-for="row in table.getRowModel().rows"
                  :key="row.id"
                  :data-state="row.getIsSelected() && 'selected'"
                >
                  <TableCell
                    v-for="cell in row.getVisibleCells()"
                    :key="cell.id"
                    class="h-[43px]"
                    :data-stacked="stackedCellRole(cell.column.id, 'name')"
                    :style="{
                      width: `${cell.column.getSize()}px`,
                      minWidth: `${cell.column.columnDef.minSize || cell.column.getSize()}px`,
                    }"
                  >
                    <FlexRender :render="cell.column.columnDef.cell" :props="cell.getContext()" />
                  </TableCell>
                </TableRow>
              </template>
              <TableRow v-else>
                <TableCell :colspan="columns.length" class="p-3">
                  <ZeroResults @clear="clearSearchAndFilters" />
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>
      </PageState>
    </div>

    <SecretDetailsDialog :secret="viewedSecret" @close="viewedSecret = null" />

    <!-- Bulk Delete Confirmation Dialog -->
    <AlertDialog v-model:open="showBulkDeleteDialog">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('secrets.delete_confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('secrets.delete_bulk_confirm', { count: bulkDeleteCount }) }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" :loading="isDeleting" @click="confirmBulkDelete">
            {{ $t('delete') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>

    <!-- Single Delete Confirmation Dialog -->
    <AlertDialog v-model:open="showSingleDeleteDialog">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('secrets.delete_confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('secrets.delete_confirm', { name: secretToDelete?.name || '' }) }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" :loading="isDeleting" @click="confirmSingleDelete">
            {{ $t('delete') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
</template>

<script lang="ts" setup>
import { PhCheck, PhCopy } from '@phosphor-icons/vue';
import type {
  ColumnDef,
  ColumnFiltersState,
  ColumnSizingState,
  ColumnVisibilityState,
  SortingState,
} from '@tanstack/vue-table';
import { FlexRender, useTable } from '@tanstack/vue-table';
import { useStorage } from '@vueuse/core';
import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import { filterButtonClass } from '~/lib/utils';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import { Checkbox } from '~/components/ui/checkbox';
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '~/components/ui/command';

import { Popover, PopoverContent, PopoverTrigger } from '~/components/ui/popover';
import EmptyState from '~/components/layout/EmptyState.vue';
import ColumnsMenu from '~/components/layout/ColumnsMenu.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import PageState from '~/components/layout/PageState.vue';
import ZeroResults from '~/components/layout/ZeroResults.vue';
import RowActions from '~/components/layout/RowActions.vue';
import { useDate } from '~/compositions/useDate';
import { webhookEventLabel } from '~/lib/event-label';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableResizeHandle,
  TableRow,
  stackedCellRole,
  sortableHeader,
} from '~/components/ui/table';
import { columnToggles, dataTableFeatures } from '~/components/ui/table/features';
import useApiClient from '~/compositions/useApiClient';
import usePermissions from '~/compositions/usePermissions';
import { useForges } from '~/compositions/useForges';
import useNotifications from '~/compositions/useNotifications';
import type { SecretScopeContext } from '~/lib/secret-scope';
import { canEditSecret } from '~/lib/secret-scope';
import SecretDetailsDialog from './SecretDetailsDialog.vue';
import type { SecretWithOrg, WebhookEvents } from '~/lib/api/types';
import { computed, defineComponent, h, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

const props = withDefaults(
  defineProps<{
    loading?: boolean;
    error?: unknown;
    secrets: SecretWithOrg[] | null;
    isDeleting: boolean;
    searchTerm: string;
    /**
     * The page this list is rendered on. `user` is the all-secrets view which
     * mixes every scope; the settings views show a single scope and treat
     * secrets inherited from broader scopes as read-only.
     */
    context?: SecretScopeContext;
  }>(),
  {
    context: 'user',
  },
);

const emit = defineEmits<{
  (event: 'retry'): void;
  (event: 'edit', secret: SecretWithOrg): void;
  (event: 'delete', secret: SecretWithOrg): void;
  (event: 'bulkDelete', secrets: SecretWithOrg[]): void;
  (event: 'update:searchTerm', value: string): void;
}>();

const { toLocaleString } = useDate();

const { t } = useI18n();
// Global secrets and registries are managed with secrets:write.
const { can } = usePermissions();
const apiClient = useApiClient();
const notifications = useNotifications();
const { forges } = useForges();

// The settings views list a single owner on a single forge, so the owner and
// forge columns and their filters only carry information in the all-secrets view
const isAllSecretsView = computed(() => props.context === 'user');

// Show forge column only when multiple forges are configured
const showForgeColumn = computed(() => isAllSecretsView.value && forges.value.length > 1);

// A repo lists its own, its org's and the global secrets, so the scope filter
// still applies there; the org and admin views only ever show one scope
const showScopeFilter = computed(() => isAllSecretsView.value || props.context === 'repo');
const showOwnerFilter = computed(() => isAllSecretsView.value);
const showForgeFilter = computed(() => showForgeColumn.value);

// Helper to check if a string is a valid URL
function isValidUrl(str: string): boolean {
  try {
    return Boolean(new URL(str));
  } catch {
    return false;
  }
}

// Helper to get forge icon name from secret's forge info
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

// The server answers with this when a value is too short to abbreviate without exposing it.
const UNPREVIEWABLE_VALUE = '***';

const { isActive: isCopied, copy } = useActionFeedback();

// The all-secrets view groups by owner; the repo view keeps the order it was
// given (repo secrets first, then inherited ones); the single-scope views sort
// by name
const defaultSorting: Record<SecretScopeContext, SortingState> = {
  user: [
    { id: 'owner', desc: false },
    { id: 'name', desc: false },
  ],
  repo: [],
  org: [{ id: 'name', desc: false }],
  admin: [{ id: 'name', desc: false }],
};

const sorting = ref<SortingState>(defaultSorting[props.context]);
const columnFilters = ref<ColumnFiltersState>([]);

// Each context shows a different set of columns and filters, so it keeps its own
// persisted table state
const storageSuffix = props.context === 'user' ? '' : `:${props.context}`;

// Load column sizing from localStorage
const COLUMN_SIZING_STORAGE_KEY = `crow-secrets-table-column-sizing${storageSuffix}`;
const loadColumnSizing = (): ColumnSizingState => {
  try {
    const saved = localStorage.getItem(COLUMN_SIZING_STORAGE_KEY);
    return saved ? JSON.parse(saved) : {};
  } catch {
    return {};
  }
};

const columnSizing = ref<ColumnSizingState>(loadColumnSizing());

// Save column sizing to localStorage whenever it changes
watch(
  columnSizing,
  (newSizing) => {
    try {
      localStorage.setItem(COLUMN_SIZING_STORAGE_KEY, JSON.stringify(newSizing));
    } catch (error) {
      console.error('Failed to save column sizing to localStorage:', error);
    }
  },
  { deep: true },
);

const rowSelection = ref({});
const selectedScopes = useStorage<string[]>(`crow:secrets-filter-scopes${storageSuffix}`, []);
const selectedOwners = useStorage<string[]>(`crow:secrets-filter-owners${storageSuffix}`, []);
const selectedForges = useStorage<string[]>(`crow:secrets-filter-forges${storageSuffix}`, []);
const columnVisibility = ref<ColumnVisibilityState>({
  source: false, // Hide source column by default
  created_at: false, // Hide added column by default
  updated_at: false, // Hide last edited column by default
  forge: false, // Forge column visibility controlled by showForgeColumn
});

// Update forge column visibility when forges are loaded
watch(
  showForgeColumn,
  (show) => {
    columnVisibility.value = { ...columnVisibility.value, forge: show };
  },
  { immediate: true },
);

// Helper to get forge icon name from forge hostname
function getForgeIconForName(forgeName: string): IconNames {
  // Check if any forge in the list matches this name and has icon info
  if (props.secrets) {
    const secret = props.secrets.find((s) => s.forge_name === forgeName);
    if (secret) {
      return getForgeIconName(secret.forge_icon, secret.forge_type, secret.forge_name);
    }
  }
  return 'repo';
}

// Alert dialog state
const showBulkDeleteDialog = ref(false);
const bulkDeleteCount = ref(0);
const showSingleDeleteDialog = ref(false);
const secretToDelete = ref<SecretWithOrg | null>(null);

function scopeLabel(scope: string) {
  const scopeMap: Record<string, string> = {
    user: t('scope.user'),
    org: t('scope.org'),
    repo: t('scope.repo'),
    global: t('scope.global'),
  };
  return scopeMap[scope] || scope;
}

function canEdit(secret: SecretWithOrg): boolean {
  return canEditSecret(secret, props.context, can('secrets:write'));
}

// Secrets the user cannot manage open a read-only view instead of the edit form.
const viewedSecret = ref<SecretWithOrg | null>(null);

function openSecret(secret: SecretWithOrg) {
  if (canEdit(secret)) {
    emit('edit', secret);
  } else {
    viewedSecret.value = secret;
  }
}

function formatTimestamp(timestamp: number): string {
  if (!timestamp) return '-';
  return toLocaleString(new Date(timestamp * 1000));
}

function handleBulkDelete() {
  // eslint-disable-next-line ts/no-use-before-define
  bulkDeleteCount.value = table.getFilteredSelectedRowModel().rows.length;
  showBulkDeleteDialog.value = true;
}

function confirmBulkDelete() {
  // eslint-disable-next-line ts/no-use-before-define
  const selected = table.getFilteredSelectedRowModel().rows.map((row) => row.original);
  const deletable = selected.filter((secret) => canEdit(secret));
  emit('bulkDelete', deletable);
  // eslint-disable-next-line ts/no-use-before-define
  table.resetRowSelection();
}

function handleSingleDelete(secret: SecretWithOrg) {
  secretToDelete.value = secret;
  showSingleDeleteDialog.value = true;
}

function confirmSingleDelete() {
  if (secretToDelete.value) {
    emit('delete', secretToDelete.value);
  }
}

// Inline secret value viewer component (tightly coupled to this view)

const SecretValueViewer = defineComponent({
  name: 'SecretValueViewer',
  props: {
    secret: {
      type: Object as () => SecretWithOrg,
      required: true,
    },
    canView: {
      type: Boolean,
      required: true,
    },
  },
  setup(props) {
    const showValue = ref(false);
    const isLoading = ref(false);
    const abbreviatedValue = ref<string | null>(null);
    const hasError = ref(false);
    const hasPreview = computed(() => !!abbreviatedValue.value && abbreviatedValue.value !== UNPREVIEWABLE_VALUE);
    const toggleLabel = computed(() => (showValue.value ? t('secrets.hide_value') : t('secrets.show_value')));

    async function toggleValue() {
      if (!props.canView) return;

      if (!showValue.value) {
        // Fetch abbreviated value
        isLoading.value = true;
        hasError.value = false;
        try {
          let result;
          if (props.secret.scope_type === 'repo' && props.secret.repo_id) {
            result = await apiClient.getSecretAbbreviated(props.secret.repo_id, props.secret.name);
          } else if ((props.secret.scope_type === 'org' || props.secret.scope_type === 'user') && props.secret.org_id) {
            result = await apiClient.getOrgSecretAbbreviated(props.secret.org_id, props.secret.name);
          } else if (props.secret.scope_type === 'global') {
            result = await apiClient.getGlobalSecretAbbreviated(props.secret.name);
          } else {
            hasError.value = true;
            return;
          }

          abbreviatedValue.value = result?.value ?? null;
          showValue.value = true;
        } catch {
          hasError.value = true;
          notifications.notify({
            title: t('notify_title_error'),
            text: t('secrets.error_viewing_value'),
            type: 'error',
          });
        } finally {
          isLoading.value = false;
        }
      } else {
        showValue.value = false;
      }
    }

    function renderValue() {
      if (!showValue.value) return h('span', { class: 'text-muted-foreground text-xs' }, '••••••••');
      if (hasPreview.value) return h('code', { class: 'text-xs' }, abbreviatedValue.value ?? '');
      return h('span', { class: 'text-muted-foreground text-xs' }, t('secrets.value_no_preview'));
    }

    return () =>
      h('div', { class: 'flex items-center gap-2' }, [
        renderValue(),
        props.canView
          ? h(
              'button',
              {
                type: 'button',
                class: [
                  'inline-flex size-[24px] items-center justify-center -my-1 rounded transition-colors hover:text-primary',
                  showValue.value ? 'bg-accent text-primary' : '',
                  hasError.value ? 'text-destructive' : '',
                ],
                onClick: toggleValue,
                disabled: isLoading.value,
                title: toggleLabel.value,
                'aria-label': `${toggleLabel.value}: ${props.secret.name}`,
                'aria-pressed': showValue.value,
              },
              isLoading.value
                ? h(Icon, { name: 'spinner', class: 'h-4 w-4 animate-spin' })
                : h(Icon, { name: showValue.value ? 'ph:eye-slash' : 'ph:eye', class: 'h-4 w-4' }),
            )
          : null,
      ]);
  },
});

const allColumns: ColumnDef<typeof dataTableFeatures, SecretWithOrg>[] = [
  {
    id: 'select',
    header: ({ table }) =>
      h(Checkbox, {
        checked: table.getIsAllPageRowsSelected() || (table.getIsSomePageRowsSelected() && 'indeterminate'),
        'onUpdate:checked': (value: boolean | 'indeterminate') => table.toggleAllPageRowsSelected(!!value),
        'aria-label': t('select_all'),
      }),
    cell: ({ row }) =>
      row.getCanSelect()
        ? h(Checkbox, {
            checked: row.getIsSelected(),
            'onUpdate:checked': (value: boolean | 'indeterminate') => row.toggleSelected(!!value),
            'aria-label': t('select_item', { name: row.original.name }),
          })
        : h('span', { class: 'block size-4' }),
    enableSorting: false,
    enableHiding: false,
    enableResizing: false,
    size: 20,
    minSize: 20,
    maxSize: 20,
  },
  {
    accessorKey: 'name',
    filterFn: (row, id, value) => {
      const name = row.getValue(id) as string;
      return name.toLowerCase().includes(String(value).toLowerCase());
    },
    header: ({ column }) => sortableHeader(column, 'Name'),
    cell: ({ row }) => {
      const secret = row.original;
      const name = row.getValue('name') as string;
      return h('div', { class: 'flex items-center gap-1' }, [
        h(
          'button',
          {
            class: 'entity-link cursor-pointer',
            onClick: () => openSecret(secret),
          },
          name,
        ),
        h(
          'button',
          {
            type: 'button',
            class:
              'row-action inline-flex size-[24px] items-center justify-center -my-1 hover:bg-muted rounded transition-colors',
            title: isCopied(name) ? t('copied') : t('copy'),
            'aria-label': `${isCopied(name) ? t('copied') : t('copy')}: ${name}`,
            onClick: (e: Event) => {
              e.stopPropagation();
              copy(name, name);
            },
          },
          h(isCopied(name) ? PhCheck : PhCopy, { class: 'h-3 w-3 text-muted-foreground' }),
        ),
        // Shared badge
        secret.is_shared
          ? h(
              Badge,
              { variant: 'outline' as const, class: 'text-xs ml-1' },
              () => `Shared from ${secret.first_owner_name || 'unknown'}`,
            )
          : null,
        // Shadow warning
        secret.is_shared && props.secrets?.some((s) => s.name === secret.name && s.id !== secret.id && !s.is_shared)
          ? h(
              'span',
              {
                class: 'text-warning ml-1',
                title: t('secrets.shadow_warning'),
              },
              h(Icon, { name: 'alert', class: 'h-4 w-4' }),
            )
          : null,
      ]);
    },
    size: 200,
    minSize: 60,
  },
  {
    id: 'value',
    header: () => t('secrets.value'),
    cell: ({ row }) => {
      const secret = row.original;
      // Determine if user can view the abbreviated value
      // User secrets: always viewable by owner
      // Org secrets: viewable by org admins
      // Repo secrets: viewable by users with push access (handled by API)
      // Global secrets: viewable by instance admins
      const canViewValue = canEdit(secret);

      return h(SecretValueViewer, {
        secret,
        canView: canViewValue,
      });
    },
    enableSorting: false,
    enableHiding: true,
    size: 180,
    minSize: 120,
  },
  {
    id: 'owner',
    accessorFn: (row) => {
      return row.scope_type === 'repo' && row.repo_name ? row.repo_name : row.org_name;
    },
    header: ({ column }) => sortableHeader(column, 'Owner'),
    cell: ({ row }) => {
      const secret = row.original;
      const ownerName = secret.scope_type === 'repo' && secret.repo_name ? secret.repo_name : secret.org_name;

      // For repo-level secrets, link to the repo page
      if (secret.scope_type === 'repo' && secret.repo_name) {
        return h(
          'a',
          {
            href: `/${secret.repo_name}`,
            class: 'text-link hover:underline',
          },
          ownerName,
        );
      }

      // For org-level secrets, link to the org page
      if (secret.scope_type === 'org' && secret.org_id) {
        return h(
          'a',
          {
            href: `/orgs/${secret.org_id}`,
            class: 'text-link hover:underline',
          },
          ownerName,
        );
      }

      // For user and global secrets, just display the text
      return h('div', {}, ownerName);
    },
    filterFn: (row, id, value) => {
      return value.includes(row.getValue(id));
    },
    size: 180,
    minSize: 80,
  },
  {
    id: 'forge',
    accessorKey: 'forge_name',
    header: () => t('forge'),
    cell: ({ row }) => {
      const secret = row.original;
      if (!secret.forge_name) {
        return h('span', { class: 'text-muted-foreground' }, '-');
      }

      const customIconUrl = getForgeCustomIconUrl(secret.forge_icon);
      const iconName = getForgeIconName(secret.forge_icon, secret.forge_type, secret.forge_name);

      return h('div', { class: 'flex items-center gap-1.5', title: secret.forge_name }, [
        customIconUrl
          ? h('img', { src: customIconUrl, class: 'h-4 w-4', alt: '' })
          : h(Icon, { name: iconName, class: 'h-4 w-4 shrink-0 text-muted-foreground' }),
        h('span', { class: 'text-sm text-muted-foreground truncate' }, secret.forge_name),
      ]);
    },
    filterFn: (row, id, value) => {
      return value.includes(row.getValue(id));
    },
    enableSorting: false,
    size: 150,
    minSize: 100,
  },
  {
    accessorKey: 'scope_type',
    id: 'scope',
    header: ({ column }) => sortableHeader(column, t('scope_type')),
    cell: ({ row }) => {
      const secret = row.original;
      return h('div', { class: 'flex items-center gap-2' }, [
        h('span', {}, scopeLabel(secret.scope_type)),
        canEdit(secret) ? null : h(Badge, { variant: 'secondary' as const }, () => t('readonly')),
      ]);
    },
    filterFn: (row, id, value) => {
      return value.includes(row.getValue(id));
    },
    size: 60,
    minSize: 60,
    maxSize: 60,
    enableResizing: false,
  },
  {
    accessorKey: 'events',
    header: () => 'Events',
    cell: ({ row }) => {
      return h(
        'div',
        { class: 'flex flex-wrap items-center gap-1' },
        (row.original.events || []).map((event: WebhookEvents) =>
          h(
            'span',
            {
              key: event,
              class: 'inline-flex items-center h-5 px-2 rounded-md border border-muted-foreground/25 bg-muted text-xs',
            },
            webhookEventLabel(event, t),
          ),
        ),
      );
    },
    enableSorting: false,
    size: 300,
    minSize: 300,
  },
  {
    accessorKey: 'source',
    header: () => 'Source',
    cell: ({ row }) => {
      const secret = row.original;
      return h('div', { class: 'capitalize' }, secret.source || 'internal');
    },
    size: 100,
    minSize: 80,
  },
  {
    accessorKey: 'created_at',
    header: ({ column }) => sortableHeader(column, t('secrets.added')),
    cell: ({ row }) => {
      const secret = row.original;
      return h('div', {}, formatTimestamp(secret.created_at));
    },
    size: 170,
    minSize: 140,
  },
  {
    accessorKey: 'updated_at',
    header: ({ column }) => sortableHeader(column, t('secrets.last_edited')),
    cell: ({ row }) => {
      const secret = row.original;
      return h('div', {}, formatTimestamp(secret.updated_at));
    },
    size: 170,
    minSize: 140,
  },
  {
    id: 'actions',
    enableHiding: false,
    enableResizing: false,
    size: 10,
    cell: ({ row }) => {
      const secret = row.original;
      if (!canEdit(secret)) {
        return null;
      }

      return h(RowActions, {
        name: secret.name,
        actions: [
          { label: t('secrets.edit'), icon: 'edit', onSelect: () => emit('edit', secret) },
          {
            label: t('secrets.delete'),
            icon: 'trash',
            destructive: true,
            onSelect: () => handleSingleDelete(secret),
          },
        ],
      });
    },
  },
];

// Owner and forge only vary in the all-secrets view, and the org and admin views
// show a single scope, so those columns are dropped rather than merely hidden:
// they would otherwise show up in the column visibility menu as dead options.
// The context cannot change while the component is mounted.
const hiddenColumnsByContext: Record<SecretScopeContext, string[]> = {
  user: [],
  repo: ['owner', 'forge'],
  org: ['owner', 'forge', 'scope'],
  admin: ['owner', 'forge', 'scope'],
};

const columns = allColumns.filter((column) => {
  const id = column.id ?? ('accessorKey' in column ? String(column.accessorKey) : '');
  return !hiddenColumnsByContext[props.context].includes(id);
});

const table = useTable({
  // Selection follows the record, so a page change or search cannot retarget a bulk action.
  getRowId: (row: SecretWithOrg) => String(row.id),
  features: dataTableFeatures,
  get data() {
    return props.secrets || [];
  },
  columns,
  enableRowSelection: (row) => canEdit(row.original),
  enableColumnResizing: true,
  columnResizeMode: 'onChange',
  onSortingChange: (updaterOrValue) => {
    sorting.value = typeof updaterOrValue === 'function' ? updaterOrValue(sorting.value) : updaterOrValue;
  },
  onColumnFiltersChange: (updaterOrValue) => {
    columnFilters.value = typeof updaterOrValue === 'function' ? updaterOrValue(columnFilters.value) : updaterOrValue;
  },
  onColumnSizingChange: (updaterOrValue) => {
    columnSizing.value = typeof updaterOrValue === 'function' ? updaterOrValue(columnSizing.value) : updaterOrValue;
  },
  onRowSelectionChange: (updaterOrValue) => {
    rowSelection.value = typeof updaterOrValue === 'function' ? updaterOrValue(rowSelection.value) : updaterOrValue;
  },
  onColumnVisibilityChange: (updaterOrValue) => {
    columnVisibility.value =
      typeof updaterOrValue === 'function' ? updaterOrValue(columnVisibility.value) : updaterOrValue;
  },
  state: {
    get sorting() {
      return sorting.value;
    },
    get columnFilters() {
      return columnFilters.value;
    },
    get columnSizing() {
      return columnSizing.value;
    },
    get rowSelection() {
      return rowSelection.value;
    },
    get columnVisibility() {
      return columnVisibility.value;
    },
  },
});

// The all-secrets endpoint filters by name server-side, so that view passes the
// term straight through. The scope-specific endpoints have no search parameter,
// so those views filter the rows they have loaded.
watch(
  () => props.searchTerm,
  (term) => {
    if (isAllSecretsView.value) return;
    table.getColumn('name')?.setFilterValue(term || undefined);
  },
);

// Map scope types to display labels
const scopeLabelMap: Record<string, string[]> = {
  Organization: ['user', 'org'],
  Repository: ['repo'],
  Global: ['global'],
};

// Array of selected labels (persisted to localStorage)
const selectedScopeLabels = useStorage<string[]>(`crow:secrets-filter-scope-labels${storageSuffix}`, []);

// Reverse mapping: scope type to label
const scopeToLabel: Record<string, string> = {
  user: 'Organization',
  org: 'Organization',
  repo: 'Repository',
  global: 'Global',
};

const uniqueScopes = computed(() => {
  const scopeColumn = table.getColumn('scope');
  if (!scopeColumn) return [];

  const facetedValues = scopeColumn.getFacetedUniqueValues();
  const scopeTypes = [...facetedValues.keys()];

  // Get unique labels
  const labels = new Set<string>();
  scopeTypes.forEach((scopeType) => {
    const label = scopeToLabel[scopeType];
    if (label) labels.add(label);
  });

  return [...labels].toSorted();
});

const uniqueOwners = computed(() => {
  const ownerColumn = table.getColumn('owner');
  if (!ownerColumn) return [];
  const facetedValues = ownerColumn.getFacetedUniqueValues();
  return [...facetedValues.keys()].toSorted();
});

const uniqueForgeNames = computed(() => {
  const forgeColumn = table.getColumn('forge');
  if (!forgeColumn) return [];
  const facetedValues = forgeColumn.getFacetedUniqueValues();
  // Filter out empty/undefined forge names
  return [...facetedValues.keys()].filter((name) => name && name.trim() !== '').sort();
});

const selectedScopeLabelsCount = computed(() => {
  return selectedScopeLabels.value.length;
});

function toggleScopeLabel(label: string, checked: boolean) {
  if (checked) {
    if (!selectedScopeLabels.value.includes(label)) {
      selectedScopeLabels.value.push(label);
    }
  } else {
    const index = selectedScopeLabels.value.indexOf(label);
    if (index > -1) {
      selectedScopeLabels.value.splice(index, 1);
    }
  }

  // Convert labels to scope types
  const newSelectedScopes: string[] = [];
  selectedScopeLabels.value.forEach((label) => {
    const scopeTypes = scopeLabelMap[label] || [];
    newSelectedScopes.push(...scopeTypes);
  });

  selectedScopes.value = newSelectedScopes;

  if (newSelectedScopes.length > 0) {
    table.getColumn('scope')?.setFilterValue(newSelectedScopes);
  } else {
    table.getColumn('scope')?.setFilterValue(undefined);
  }
}

function clearScopeFilters() {
  selectedScopeLabels.value = [];
  selectedScopes.value = [];
  table.getColumn('scope')?.setFilterValue(undefined);
}

function toggleOwnerFilter(owner: string, checked: boolean) {
  if (checked) {
    if (!selectedOwners.value.includes(owner)) {
      selectedOwners.value.push(owner);
    }
  } else {
    const index = selectedOwners.value.indexOf(owner);
    if (index > -1) {
      selectedOwners.value.splice(index, 1);
    }
  }

  if (selectedOwners.value.length > 0) {
    table.getColumn('owner')?.setFilterValue(selectedOwners.value);
  } else {
    table.getColumn('owner')?.setFilterValue(undefined);
  }
}

function clearOwnerFilters() {
  selectedOwners.value = [];
  table.getColumn('owner')?.setFilterValue(undefined);
}

function toggleForgeFilter(forge: string, checked: boolean) {
  if (checked) {
    if (!selectedForges.value.includes(forge)) {
      selectedForges.value.push(forge);
    }
  } else {
    const index = selectedForges.value.indexOf(forge);
    if (index > -1) {
      selectedForges.value.splice(index, 1);
    }
  }

  if (selectedForges.value.length > 0) {
    table.getColumn('forge')?.setFilterValue(selectedForges.value);
  } else {
    table.getColumn('forge')?.setFilterValue(undefined);
  }
}

function clearToolbarFilters() {
  clearScopeFilters();
  clearOwnerFilters();
  clearForgeFilters();
}

function clearForgeFilters() {
  selectedForges.value = [];
  table.getColumn('forge')?.setFilterValue(undefined);
}

// Apply persisted filters on mount
onMounted(() => {
  // Apply the initial search term in the views that filter client-side
  if (!isAllSecretsView.value && props.searchTerm) {
    table.getColumn('name')?.setFilterValue(props.searchTerm);
  }

  // Apply scope filters
  if (selectedScopeLabels.value.length > 0) {
    const scopeTypes: string[] = [];
    selectedScopeLabels.value.forEach((label) => {
      const types = scopeLabelMap[label] || [];
      scopeTypes.push(...types);
    });
    if (scopeTypes.length > 0) {
      selectedScopes.value = scopeTypes;
      table.getColumn('scope')?.setFilterValue(scopeTypes);
    }
  }

  // Apply owner filters
  if (selectedOwners.value.length > 0) {
    table.getColumn('owner')?.setFilterValue(selectedOwners.value);
  }

  // Apply forge filters
  if (selectedForges.value.length > 0) {
    table.getColumn('forge')?.setFilterValue(selectedForges.value);
  }
});

const filtering = computed(
  () =>
    !!props.searchTerm ||
    selectedScopeLabelsCount.value + selectedOwners.value.length + selectedForges.value.length > 0,
);

function clearSearchAndFilters() {
  clearToolbarFilters();
  emit('update:searchTerm', '');
}
</script>
