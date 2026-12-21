<template>
  <div class="space-y-3">
    <div class="space-y-4">
      <ListToolbar
        :search="props.searchTerm"
        :disabled="!!error && !repos?.length"
        :filter-count="selectedOwners.length"
        @update:search="$emit('update:searchTerm', $event)"
        @clear-filters="clearOwnerFilter"
      >
        <template v-if="owners.length > 1" #filters>
          <!-- Owner Filter -->
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(selectedOwners.length > 0)">
                <Icon name="filter" class="mr-2 h-4 w-4" />
                {{ $t('owner') }}
                <template v-if="selectedOwners.length > 0">
                  <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
                  <span class="mx-2" aria-hidden="true">|</span>
                  <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
                  <Badge variant="secondary" class="rounded-sm px-1 font-normal">
                    {{ selectedOwners.length }}
                  </Badge>
                </template>
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent class="w-[200px]" align="start">
              <div class="max-h-[300px] overflow-y-auto">
                <DropdownMenuCheckboxItem
                  v-for="owner in owners"
                  :key="owner"
                  :model-value="selectedOwners.includes(owner)"
                  @update:model-value="(value) => toggleOwner(owner, !!value)"
                >
                  {{ owner }}
                </DropdownMenuCheckboxItem>
              </div>
              <template v-if="selectedOwners.length > 0">
                <DropdownMenuSeparator />
                <DropdownMenuItem @click="clearOwnerFilter">
                  {{ $t('clear_filters') }}
                </DropdownMenuItem>
              </template>
            </DropdownMenuContent>
          </DropdownMenu>
        </template>
        <template v-if="props.canManage && table.getFilteredSelectedRowModel().rows.length > 0" #actions>
          <span class="text-sm text-muted-foreground">
            {{ table.getFilteredSelectedRowModel().rows.length }} {{ $t('selected') }}
          </span>
          <Button variant="outline" size="sm" @click="handleBulkDisable">
            <Icon name="ph:power" class="h-4 w-4 mr-2" />
            {{ $t('admin.settings.repos.disable') }}
          </Button>
          <Button variant="destructive-outline" size="sm" @click="handleBulkDelete">
            <Icon name="trash" class="h-4 w-4 mr-2" />
            {{ $t('delete') }}
          </Button>
        </template>
      </ListToolbar>

      <!-- Table -->
      <PageState
        :loading="loading"
        :error="error"
        :empty="!repos?.length"
        :error-title="$t('admin.settings.repos.load_failed')"
        @retry="$emit('retry')"
      >
        <template #empty>
          <ZeroResults v-if="filtering" @clear="clearSearchAndFilters" />
          <EmptyState v-else icon="repo" :title="$t('admin.settings.repos.none')"
            ><slot name="empty-action"
          /></EmptyState>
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
                    :data-stacked="stackedCellRole(cell.column.id, 'full_name', { hidden: ['owner'] })"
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

    <!-- Bulk Disable Confirmation Dialog -->
    <AlertDialog v-model:open="showBulkDisableDialog">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('admin.settings.repos.disable_confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{
              $t('admin.settings.repos.disable_bulk_confirm', {
                count: bulkActionCount,
              })
            }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" :loading="isBulkUpdating === true" @click="confirmBulkDisable">
            {{ $t('admin.settings.repos.disable') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>

    <!-- Bulk Delete Confirmation Dialog -->
    <AlertDialog v-model:open="showBulkDeleteDialog">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('admin.settings.repos.delete_confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{
              $t('admin.settings.repos.delete_bulk_confirm', {
                count: bulkActionCount,
              })
            }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" :loading="isBulkUpdating === true" @click="confirmBulkDelete">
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
  RowSelectionState,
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
import { useForges } from '~/compositions/useForges';
import type { Forge, Repo } from '~/lib/api/types';
import { computed, h, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

const props = withDefaults(
  defineProps<{
    loading?: boolean;
    error?: unknown;
    repos: Repo[] | null;
    searchTerm: string;
    // Whether the bulk disable and delete actions are shown.
    canManage?: boolean;
    isBulkUpdating?: boolean;
  }>(),
  { canManage: true },
);

const emit = defineEmits<{
  (event: 'retry'): void;
  (event: 'update:searchTerm', value: string): void;
  (event: 'bulkDisable', repos: Repo[]): void;
  (event: 'bulkDelete', repos: Repo[]): void;
}>();

const { t } = useI18n();
const router = useRouter();
const { forges, getForgeById } = useForges();

const { isActive: isCopied, copy } = useActionFeedback();

const sorting = ref<SortingState>([{ id: 'full_name', desc: false }]);
const columnFilters = ref<ColumnFiltersState>([]);
// The owner already leads every repository name.
const columnVisibility = ref<ColumnVisibilityState>({ owner: false });
// The same icon on every row says nothing until there is more than one forge to tell apart.
watch(
  () => forges.value.length,
  (count) => {
    columnVisibility.value = { ...columnVisibility.value, forge: count > 1 };
  },
  { immediate: true },
);
const rowSelection = ref<RowSelectionState>({});

// Extract unique owners from repos
const owners = computed(() => {
  if (!props.repos) return [];
  const ownerSet = new Set(props.repos.map((repo) => repo.owner));
  return [...ownerSet].toSorted();
});

// Load column sizing from localStorage
const COLUMN_SIZING_STORAGE_KEY = 'crow-repos-table-column-sizing';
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

const selectedOwners = useStorage<string[]>('crow:repos-filter-owners', []);

// Alert dialog state
const showBulkDisableDialog = ref(false);
const showBulkDeleteDialog = ref(false);
const bulkActionCount = ref(0);

function getForgeForRepo(repo: Repo): Forge | null {
  return getForgeById(repo.forge_id);
}

// Map forge types to local icon names
function getForgeIconName(forge: Forge): IconNames {
  if (forge.url.toLowerCase().includes('codeberg')) {
    return 'codeberg';
  }
  if (forge.url.toLowerCase().includes('codefloe')) {
    return 'codefloe';
  }

  const typeToIcon: Record<string, IconNames> = {
    github: 'github',
    gitlab: 'gitlab',
    gitea: 'gitea',
    forgejo: 'forgejo',
    bitbucket: 'bitbucket',
    'bitbucket-dc': 'bitbucket',
    addon: 'repo',
  };

  return typeToIcon[forge.type] || 'repo';
}

function getForgeHostname(forge: Forge | null): string {
  if (!forge?.url) return '';
  try {
    const url = new URL(forge.url);
    return url.hostname;
  } catch {
    return forge.url;
  }
}

function handleBulkDisable() {
  showBulkDisableDialog.value = true;
}

function handleBulkDelete() {
  // eslint-disable-next-line ts/no-use-before-define
  bulkActionCount.value = table.getFilteredSelectedRowModel().rows.length;
  showBulkDeleteDialog.value = true;
}

const columns: ColumnDef<typeof dataTableFeatures, Repo>[] = [
  {
    id: 'select',
    header: ({ table }) =>
      h(Checkbox, {
        modelValue: table.getIsAllPageRowsSelected() || (table.getIsSomePageRowsSelected() && 'indeterminate'),
        'onUpdate:modelValue': (value: boolean | 'indeterminate') => table.toggleAllPageRowsSelected(!!value),
        'aria-label': t('select_all'),
      }),
    cell: ({ row }) =>
      h(Checkbox, {
        modelValue: row.getIsSelected(),
        'onUpdate:modelValue': (value: boolean | 'indeterminate') => row.toggleSelected(!!value),
        'aria-label': t('select_item', { name: row.original.full_name }),
      }),
    enableSorting: false,
    enableHiding: false,
    size: 20,
    minSize: 20,
    maxSize: 20,
  },
  {
    accessorKey: 'full_name',
    header: ({ column }) => sortableHeader(column, t('admin.settings.repos.name')),
    cell: ({ row }) => {
      const repo = row.original;
      const fullName = repo.full_name;
      return h('div', { class: 'flex items-center gap-1' }, [
        h(
          'a',
          {
            href: `/repos/${repo.id}`,
            class: 'entity-link cursor-pointer',
            onClick: (e: Event) => {
              e.preventDefault();
              router.push({ name: 'repo', params: { repoId: repo.id } });
            },
          },
          fullName,
        ),
        h(
          'button',
          {
            type: 'button',
            class:
              'row-action inline-flex size-[24px] items-center justify-center -my-1 hover:bg-muted rounded transition-colors',
            title: isCopied(fullName) ? t('copied') : t('copy'),
            onClick: (e: Event) => {
              e.stopPropagation();
              copy(fullName, fullName);
            },
          },
          h(isCopied(fullName) ? PhCheck : PhCopy, { class: 'h-3 w-3 text-muted-foreground' }),
        ),
      ]);
    },
    size: 300,
    minSize: 150,
  },
  {
    accessorKey: 'owner',
    header: ({ column }) => sortableHeader(column, t('owner')),
    cell: ({ row }) => h('div', {}, row.getValue('owner')),
    filterFn: (row, _id, value: string[]) => {
      if (!value || value.length === 0) return true;
      return value.includes(row.original.owner);
    },
    size: 150,
    minSize: 100,
  },
  {
    id: 'forge',
    header: () => t('admin.settings.repos.forge'),
    cell: ({ row }) => {
      const repo = row.original;
      const forge = getForgeForRepo(repo);
      if (!forge || !repo.forge_url) return null;
      return h(
        'a',
        {
          href: repo.forge_url,
          target: '_blank',
          title: `View ${repo.full_name} on ${getForgeHostname(forge)}`,
          'aria-label': `View ${repo.full_name} on ${getForgeHostname(forge)}`,
          class: 'inline-flex items-center justify-center size-[24px] hover:opacity-80 transition-opacity',
        },
        h(Icon, { name: getForgeIconName(forge), class: 'h-4 w-4' }),
      );
    },
    enableSorting: false,
    size: 80,
    minSize: 60,
  },
  {
    accessorKey: 'id',
    header: ({ column }) => sortableHeader(column, 'ID'),
    cell: ({ row }) => h('div', {}, [h('span', { class: 'md:hidden' }, 'ID '), String(row.getValue('id'))]),
    size: 80,
    minSize: 60,
  },
  {
    id: 'actions',
    enableHiding: false,
    size: 10,
    cell: ({ row }) => {
      const repo = row.original;

      return h(RowActions, {
        name: repo.full_name,
        actions: [
          {
            label: t('admin.settings.repos.view'),
            icon: 'chevron-right',
            onSelect: () => router.push({ name: 'repo', params: { repoId: repo.id } }),
          },
          {
            label: t('admin.settings.repos.settings'),
            icon: 'settings-outline',
            onSelect: () => router.push({ name: 'repo-settings', params: { repoId: repo.id } }),
          },
        ],
      });
    },
  },
];

const table = useTable({
  // Selection follows the record, so a page change or search cannot retarget a bulk action.
  getRowId: (row: Repo) => String(row.id),
  features: dataTableFeatures,
  get data() {
    return props.repos || [];
  },
  columns,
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
  onColumnVisibilityChange: (updaterOrValue) => {
    columnVisibility.value =
      typeof updaterOrValue === 'function' ? updaterOrValue(columnVisibility.value) : updaterOrValue;
  },
  onRowSelectionChange: (updaterOrValue) => {
    rowSelection.value = typeof updaterOrValue === 'function' ? updaterOrValue(rowSelection.value) : updaterOrValue;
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
    get columnVisibility() {
      return columnVisibility.value;
    },
    get rowSelection() {
      return rowSelection.value;
    },
  },
});

function confirmBulkDisable() {
  const selected = table.getFilteredSelectedRowModel().rows.map((row) => row.original);
  emit('bulkDisable', selected);
  table.resetRowSelection();
}

function confirmBulkDelete() {
  const selected = table.getFilteredSelectedRowModel().rows.map((row) => row.original);
  emit('bulkDelete', selected);
  table.resetRowSelection();
}

function toggleOwner(owner: string, checked: boolean) {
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

function clearOwnerFilter() {
  selectedOwners.value = [];
  table.getColumn('owner')?.setFilterValue(undefined);
}

// Initialize filters from localStorage on mount
onMounted(() => {
  if (selectedOwners.value.length > 0) {
    table.getColumn('owner')?.setFilterValue(selectedOwners.value);
  }
});

const filtering = computed(() => !!props.searchTerm || selectedOwners.value.length > 0);

function clearSearchAndFilters() {
  clearOwnerFilter();
  emit('update:searchTerm', '');
}
</script>
