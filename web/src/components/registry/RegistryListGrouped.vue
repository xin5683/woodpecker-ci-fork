<template>
  <div class="space-y-3 text-foreground">
    <div class="space-y-4">
      <ListToolbar
        :disabled="!!error && !registries?.length"
        :search="searchTerm"
        :filter-count="selectedScopeLabelsCount + selectedOwners.length + selectedForges.length"
        @update:search="$emit('update:searchTerm', $event)"
        @clear-filters="clearToolbarFilters"
      >
        <template #filters>
          <!-- Scope Filter -->
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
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
            </DropdownMenuTrigger>
            <DropdownMenuContent class="w-[200px]" align="start">
              <div class="max-h-[300px] overflow-y-auto">
                <DropdownMenuCheckboxItem
                  v-for="label in uniqueScopes"
                  :key="label"
                  :model-value="selectedScopeLabels.includes(label)"
                  @update:model-value="(value) => toggleScopeLabel(label, !!value)"
                >
                  {{ label }}
                </DropdownMenuCheckboxItem>
              </div>
              <template v-if="selectedScopes.length > 0">
                <DropdownMenuSeparator />
                <DropdownMenuItem @click="clearScopeFilters">
                  {{ $t('clear_filters') }}
                </DropdownMenuItem>
              </template>
            </DropdownMenuContent>
          </DropdownMenu>

          <!-- Owner Filter -->
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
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
            </DropdownMenuTrigger>
            <DropdownMenuContent class="w-[200px]" align="start">
              <div class="max-h-[300px] overflow-y-auto">
                <DropdownMenuCheckboxItem
                  v-for="owner in uniqueOwners"
                  :key="owner"
                  :checked="selectedOwners.includes(owner)"
                  @select="
                    (e) => {
                      e.preventDefault();
                      toggleOwnerFilter(owner, !selectedOwners.includes(owner));
                    }
                  "
                >
                  {{ owner }}
                </DropdownMenuCheckboxItem>
              </div>
              <template v-if="selectedOwners.length > 0">
                <DropdownMenuSeparator />
                <DropdownMenuItem @click="clearOwnerFilters">
                  {{ $t('clear_filters') }}
                </DropdownMenuItem>
              </template>
            </DropdownMenuContent>
          </DropdownMenu>

          <!-- Forge Filter (only shown when multiple forges configured) -->
          <DropdownMenu v-if="showForgeColumn" :modal="false">
            <DropdownMenuTrigger as-child>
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
            </DropdownMenuTrigger>
            <DropdownMenuContent class="w-[220px]" align="start">
              <div class="max-h-[300px] overflow-y-auto">
                <DropdownMenuCheckboxItem
                  v-for="forge in uniqueForgeNames"
                  :key="forge"
                  :checked="selectedForges.includes(forge)"
                  @select="
                    (e) => {
                      e.preventDefault();
                      toggleForgeFilter(forge, !selectedForges.includes(forge));
                    }
                  "
                >
                  <div class="flex items-center gap-2">
                    <Icon :name="getForgeIconForName(forge)" class="h-4 w-4 text-muted-foreground" />
                    <span>{{ forge }}</span>
                  </div>
                </DropdownMenuCheckboxItem>
              </div>
              <template v-if="selectedForges.length > 0">
                <DropdownMenuSeparator />
                <DropdownMenuItem @click="clearForgeFilters">
                  {{ $t('clear_filters') }}
                </DropdownMenuItem>
              </template>
            </DropdownMenuContent>
          </DropdownMenu>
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
        :empty="!registries?.length"
        :error-title="$t('registries.load_failed')"
        @retry="$emit('retry')"
      >
        <template #empty>
          <ZeroResults v-if="filtering" @clear="clearSearchAndFilters" />
          <EmptyState v-else icon="docker" :title="$t('registries.none')"><slot name="empty-action" /></EmptyState>
        </template>
        <div class="rounded-md border">
          <Table stacked>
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
                    :data-stacked="stackedCellRole(cell.column.id, 'address')"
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

    <!-- Bulk Delete Confirmation Dialog -->
    <AlertDialog v-model:open="showBulkDeleteDialog">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('registries.delete_confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('registries.delete_bulk_confirm', { count: bulkDeleteCount }) }}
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
          <AlertDialogTitle>{{ $t('registries.delete_confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('registries.delete_confirm', { name: registryToDelete?.address || '' }) }}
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
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import EmptyState from '~/components/layout/EmptyState.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import PageState from '~/components/layout/PageState.vue';
import ZeroResults from '~/components/layout/ZeroResults.vue';
import RowActions from '~/components/layout/RowActions.vue';
import { useDate } from '~/compositions/useDate';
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
import { dataTableFeatures } from '~/components/ui/table/features';
import usePermissions from '~/compositions/usePermissions';
import { useForges } from '~/compositions/useForges';
import type { RegistryWithOrg } from '~/lib/api/types';
import { registryTypeText } from '~/lib/registry-form';
import { computed, h, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

const props = defineProps<{
  loading?: boolean;
  error?: unknown;
  registries: RegistryWithOrg[] | null;
  isDeleting: boolean;
  searchTerm: string;
}>();

const emit = defineEmits<{
  (event: 'retry'): void;
  (event: 'edit', registry: RegistryWithOrg): void;
  (event: 'delete', registry: RegistryWithOrg): void;
  (event: 'bulkDelete', registries: RegistryWithOrg[]): void;
  (event: 'update:searchTerm', value: string): void;
}>();

const { toLocaleString } = useDate();

const { t } = useI18n();
// Global secrets and registries are managed with secrets:write.
const { can } = usePermissions();
const { forges } = useForges();

// Show forge column only when multiple forges are configured
const showForgeColumn = computed(() => forges.value.length > 1);

// Helper to check if a string is a valid URL
function isValidUrl(str: string): boolean {
  try {
    return Boolean(new URL(str));
  } catch {
    return false;
  }
}

// Helper to get forge icon name from registry's forge info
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

const { isActive: isCopied, copy } = useActionFeedback();

const sorting = ref<SortingState>([
  { id: 'owner', desc: false },
  { id: 'address', desc: false },
]);
const columnFilters = ref<ColumnFiltersState>([]);

// Load column sizing from localStorage
const COLUMN_SIZING_STORAGE_KEY = 'crow-registries-table-column-sizing';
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
const selectedScopes = ref<string[]>([]);
const selectedOwners = ref<string[]>([]);
const selectedForges = ref<string[]>([]);
const columnVisibility = ref<ColumnVisibilityState>({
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
  // Check if any registry in the list matches this name and has icon info
  if (props.registries) {
    const registry = props.registries.find((r) => r.forge_name === forgeName);
    if (registry) {
      return getForgeIconName(registry.forge_icon, registry.forge_type, registry.forge_name);
    }
  }
  return 'repo';
}

// Alert dialog state
const showBulkDeleteDialog = ref(false);
const bulkDeleteCount = ref(0);
const showSingleDeleteDialog = ref(false);
const registryToDelete = ref<RegistryWithOrg | null>(null);

function scopeLabel(scope: string) {
  const scopeMap: Record<string, string> = {
    user: t('scope.user'),
    org: t('scope.org'),
    repo: t('scope.repo'),
    global: t('scope.global'),
  };
  return scopeMap[scope] || scope;
}

function canEdit(registry: RegistryWithOrg): boolean {
  if (registry.scope_type === 'user') return true;
  if (registry.scope_type === 'global') return can('secrets:write');
  return registry.scope_type === 'org';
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
  const deletable = selected.filter((registry) => canEdit(registry));
  emit('bulkDelete', deletable);
  // eslint-disable-next-line ts/no-use-before-define
  table.resetRowSelection();
}

function handleSingleDelete(registry: RegistryWithOrg) {
  registryToDelete.value = registry;
  showSingleDeleteDialog.value = true;
}

function confirmSingleDelete() {
  if (registryToDelete.value) {
    emit('delete', registryToDelete.value);
  }
}

const columns: ColumnDef<typeof dataTableFeatures, RegistryWithOrg>[] = [
  {
    id: 'select',
    header: ({ table }) =>
      h(Checkbox, {
        modelValue: table.getIsAllPageRowsSelected() || (table.getIsSomePageRowsSelected() && 'indeterminate'),
        'onUpdate:modelValue': (value: boolean | 'indeterminate') => table.toggleAllPageRowsSelected(!!value),
        'aria-label': t('select_all'),
      }),
    cell: ({ row }) =>
      row.getCanSelect()
        ? h(Checkbox, {
            modelValue: row.getIsSelected(),
            'onUpdate:modelValue': (value: boolean | 'indeterminate') => row.toggleSelected(!!value),
            'aria-label': t('select_item', { name: row.original.address }),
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
    accessorKey: 'address',
    header: ({ column }) => sortableHeader(column, 'Address'),
    cell: ({ row }) => {
      const registry = row.original;
      const address = row.getValue('address') as string;
      return h('div', { class: 'flex items-center gap-1' }, [
        h(
          'button',
          {
            class: 'entity-link cursor-pointer',
            onClick: () => emit('edit', registry),
          },
          address,
        ),
        h(
          'button',
          {
            type: 'button',
            class:
              'row-action inline-flex size-[24px] items-center justify-center -my-1 hover:bg-muted rounded transition-colors',
            title: isCopied(address) ? t('copied') : t('copy'),
            onClick: (e: Event) => {
              e.stopPropagation();
              copy(address, address);
            },
          },
          h(isCopied(address) ? PhCheck : PhCopy, { class: 'h-3 w-3 text-muted-foreground' }),
        ),
      ]);
    },
    size: 250,
    minSize: 60,
  },
  {
    accessorKey: 'username',
    header: ({ column }) => sortableHeader(column, 'Username'),
    cell: ({ row }) => {
      const type = row.original.type;
      if (type && type !== 'static') {
        return h(Badge, { variant: 'secondary', class: 'text-xs' }, () => registryTypeText(type, t).label);
      }
      return h('div', {}, row.getValue('username'));
    },
    size: 150,
    minSize: 100,
  },
  {
    id: 'owner',
    accessorFn: (row) => {
      return row.org_name;
    },
    header: ({ column }) => sortableHeader(column, 'Owner'),
    cell: ({ row }) => h('div', {}, row.getValue('owner')),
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
      const registry = row.original;
      if (!registry.forge_name) {
        return h('span', { class: 'text-muted-foreground' }, '-');
      }

      const customIconUrl = getForgeCustomIconUrl(registry.forge_icon);
      const iconName = getForgeIconName(registry.forge_icon, registry.forge_type, registry.forge_name);

      return h('div', { class: 'flex items-center gap-1.5', title: registry.forge_name }, [
        customIconUrl
          ? h('img', { src: customIconUrl, class: 'h-4 w-4', alt: '' })
          : h(Icon, { name: iconName, class: 'h-4 w-4 shrink-0 text-muted-foreground' }),
        h('span', { class: 'text-sm text-muted-foreground truncate' }, registry.forge_name),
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
      const registry = row.original;
      return h('div', { class: 'flex items-center gap-2' }, [
        h('span', {}, scopeLabel(registry.scope_type)),
        canEdit(registry) ? null : h(Badge, { variant: 'secondary' as const }, () => t('readonly')),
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
    accessorKey: 'created_at',
    header: ({ column }) => sortableHeader(column, t('registries.added')),
    cell: ({ row }) => {
      const registry = row.original;
      return h('div', {}, formatTimestamp(registry.created_at));
    },
    size: 170,
    minSize: 140,
  },
  {
    accessorKey: 'updated_at',
    header: ({ column }) => sortableHeader(column, t('registries.last_edited')),
    cell: ({ row }) => {
      const registry = row.original;
      return h('div', {}, formatTimestamp(registry.updated_at));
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
      const registry = row.original;
      if (!canEdit(registry)) {
        return null;
      }

      return h(RowActions, {
        name: registry.address,
        actions: [
          { label: t('registries.edit'), icon: 'edit', onSelect: () => emit('edit', registry) },
          {
            label: t('registries.delete'),
            icon: 'trash',
            destructive: true,
            onSelect: () => handleSingleDelete(registry),
          },
        ],
      });
    },
  },
];

const table = useTable({
  // Selection follows the record, so a page change or search cannot retarget a bulk action.
  getRowId: (row: RegistryWithOrg) => String(row.id),
  features: dataTableFeatures,
  get data() {
    return props.registries || [];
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

// Map scope types to display labels
const scopeLabelMap: Record<string, string[]> = {
  Organization: ['user', 'org'],
  Repository: ['repo'],
  Global: ['global'],
};

// Array of selected labels
const selectedScopeLabels = ref<string[]>([]);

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
