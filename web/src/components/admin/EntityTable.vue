<template>
  <div class="space-y-3 text-foreground">
    <div class="space-y-4">
      <ListToolbar
        :search="props.searchTerm"
        :disabled="!!error && !entities?.length"
        :filter-count="selectedEntityTypes.length + (showAdminsOnly ? 1 : 0)"
        @update:search="$emit('update:searchTerm', $event)"
        @clear-filters="clearToolbarFilters"
      >
        <template #filters>
          <!-- Entity Type Filter -->
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(selectedEntityTypes.length > 0)">
                <Icon name="filter" class="mr-2 h-4 w-4" />
                {{ $t('admin.settings.entities.entity_type') }}
                <template v-if="selectedEntityTypes.length > 0">
                  <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
                  <span class="mx-2" aria-hidden="true">|</span>
                  <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
                  <Badge variant="secondary" class="rounded-sm px-1 font-normal">
                    {{ selectedEntityTypes.length }}
                  </Badge>
                </template>
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent class="w-[200px]" align="start">
              <div class="max-h-[300px] overflow-y-auto">
                <DropdownMenuCheckboxItem
                  :model-value="selectedEntityTypes.includes('user')"
                  @update:model-value="(value) => toggleEntityType('user', !!value)"
                >
                  {{ $t('admin.settings.entities.type_user') }}
                </DropdownMenuCheckboxItem>
                <DropdownMenuCheckboxItem
                  :model-value="selectedEntityTypes.includes('org')"
                  @update:model-value="(value) => toggleEntityType('org', !!value)"
                >
                  {{ $t('admin.settings.entities.type_org') }}
                </DropdownMenuCheckboxItem>
              </div>
              <template v-if="selectedEntityTypes.length > 0">
                <DropdownMenuSeparator />
                <DropdownMenuItem @click="clearEntityTypeFilter">
                  {{ $t('clear_filters') }}
                </DropdownMenuItem>
              </template>
            </DropdownMenuContent>
          </DropdownMenu>
          <!-- Admin Filter Toggle -->
          <div class="flex items-center gap-2">
            <Switch id="entities-admins-only" :model-value="showAdminsOnly" @update:model-value="toggleAdminFilter" />
            <label for="entities-admins-only" class="text-sm text-muted-foreground">
              {{ $t('admin.settings.entities.show_admins_only') }}
            </label>
          </div>
        </template>
        <template #view>
          <ColumnsMenu :columns="columnToggles(table)" />
        </template>
        <template v-if="canSelect && table.getFilteredSelectedRowModel().rows.length > 0" #actions>
          <span class="text-sm text-muted-foreground">
            {{ table.getFilteredSelectedRowModel().rows.length }} {{ $t('selected') }}
          </span>
          <Button v-if="hasSelectedUsers && props.canWrite" variant="outline" size="sm" @click="handleBulkToggleAdmin">
            <Icon name="user" class="h-4 w-4 mr-2" />
            {{ $t('admin.settings.entities.toggle_admin') }}
          </Button>
          <Button v-if="canDeleteSelection" variant="destructive-outline" size="sm" @click="handleBulkDelete">
            <Icon name="trash" class="h-4 w-4 mr-2" />
            {{ $t('delete') }}
          </Button>
        </template>
      </ListToolbar>

      <!-- Table -->
      <PageState
        :loading="loading"
        :error="error"
        :empty="!entities?.length"
        :error-title="$t('admin.settings.entities.load_failed')"
        @retry="$emit('retry')"
      >
        <template #empty>
          <ZeroResults v-if="filtering" @clear="clearSearchAndFilters" />
          <EmptyState v-else icon="user" :title="$t('admin.settings.entities.none')"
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
                    :data-stacked="stackedCellRole(cell.column.id, 'name', { status: 'entity_type' })"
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

    <UserRolesDialog
      :open="rolesUser !== null"
      :user="rolesUser"
      @update:open="(open) => !open && (rolesUser = null)"
      @saved="emit('rolesSaved')"
    />

    <!-- Bulk Delete Confirmation Dialog -->
    <AlertDialog v-model:open="showBulkDeleteDialog">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('admin.settings.entities.delete_confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{
              $t('admin.settings.entities.delete_bulk_confirm', {
                count: bulkDeleteCount,
              })
            }}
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
          <AlertDialogTitle>{{ $t('admin.settings.entities.delete_confirm_title') }}</AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('admin.settings.entities.delete_confirm', { name: entityToDelete?.name || '' }) }}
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
import UserRolesDialog from '~/components/admin/UserRolesDialog.vue';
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
import { Switch } from '~/components/ui/switch';
import EmptyState from '~/components/layout/EmptyState.vue';
import ColumnsMenu from '~/components/layout/ColumnsMenu.vue';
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
import { columnToggles, dataTableFeatures } from '~/components/ui/table/features';
import { useForges } from '~/compositions/useForges';
import useRoleTexts from '~/compositions/useRoleTexts';
import type { Entity, Forge, InstanceRole, UserEntity } from '~/lib/api/types';
import { isUserEntity } from '~/lib/api/types';
import { computed, h, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

const props = withDefaults(
  defineProps<{
    loading?: boolean;
    error?: unknown;
    entities: Entity[] | null;
    isDeleting: boolean;
    searchTerm: string;
    // Whether users can be edited, deleted and get roles assigned (users:write).
    canWrite?: boolean;
    // Whether orgs can be deleted (orgs:delete).
    canDeleteOrgs?: boolean;
  }>(),
  { canWrite: true, canDeleteOrgs: true },
);

const emit = defineEmits<{
  (event: 'retry'): void;
  (event: 'editUser', entity: Entity): void;
  (event: 'delete', entity: Entity): void;
  (event: 'bulkDelete', entities: Entity[]): void;
  (event: 'bulkToggleAdmin', entities: Entity[]): void;
  (event: 'rolesSaved'): void;
  (event: 'update:searchTerm', value: string): void;
}>();

const { t } = useI18n();
const router = useRouter();
const { forges, primaryForge } = useForges();
const roleTexts = useRoleTexts();

// The user whose roles are being edited, null while the dialog is closed.
const rolesUser = ref<UserEntity | null>(null);

function canDeleteEntity(entity: Entity): boolean {
  return entity.entity_type === 'user' ? props.canWrite : props.canDeleteOrgs;
}

// Selecting rows is only useful with a bulk action the user may run.
const canSelect = computed(() => props.canWrite || props.canDeleteOrgs);

const { isActive: isCopied, copy } = useActionFeedback();

const sorting = ref<SortingState>([{ id: 'name', desc: false }]);
const columnFilters = ref<ColumnFiltersState>([]);
const rowSelection = ref({});
// Users and organizations number their ids separately, so an id does not identify a row here.
const columnVisibility = ref<ColumnVisibilityState>({ id: false });
// The same icon on every row says nothing until there is more than one forge to tell apart.
watch(
  () => forges.value.length,
  (count) => {
    columnVisibility.value = { ...columnVisibility.value, forge: count > 1 };
  },
  { immediate: true },
);

// Load column sizing from localStorage
const COLUMN_SIZING_STORAGE_KEY = 'crow-entities-table-column-sizing';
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

const selectedEntityTypes = useStorage<string[]>('crow:entities-filter-types', []);
const showAdminsOnly = useStorage<boolean>('crow:entities-filter-admins-only', false);

// Alert dialog state
const showBulkDeleteDialog = ref(false);
const bulkDeleteCount = ref(0);
const showSingleDeleteDialog = ref(false);
const entityToDelete = ref<Entity | null>(null);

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

function getEntityForgeUrl(entity: Entity): string {
  if (!primaryForge.value?.url || !entity.name) return '';
  try {
    const baseUrl = primaryForge.value.url.endsWith('/') ? primaryForge.value.url.slice(0, -1) : primaryForge.value.url;
    return `${baseUrl}/${entity.name}`;
  } catch {
    return '';
  }
}

function handleBulkDelete() {
  // eslint-disable-next-line ts/no-use-before-define
  bulkDeleteCount.value = table.getFilteredSelectedRowModel().rows.length;
  showBulkDeleteDialog.value = true;
}

function handleSingleDelete(entity: Entity) {
  entityToDelete.value = entity;
  showSingleDeleteDialog.value = true;
}

function confirmSingleDelete() {
  if (entityToDelete.value) {
    emit('delete', entityToDelete.value);
  }
}

const columns: ColumnDef<typeof dataTableFeatures, Entity>[] = [
  {
    id: 'select',
    header: ({ table }) =>
      canSelect.value
        ? h(Checkbox, {
            modelValue: table.getIsAllPageRowsSelected() || (table.getIsSomePageRowsSelected() && 'indeterminate'),
            'onUpdate:modelValue': (value: boolean | 'indeterminate') => table.toggleAllPageRowsSelected(!!value),
            'aria-label': t('select_all'),
          })
        : null,
    cell: ({ row }) =>
      canSelect.value
        ? h(Checkbox, {
            modelValue: row.getIsSelected(),
            'onUpdate:modelValue': (value: boolean | 'indeterminate') => row.toggleSelected(!!value),
            'aria-label': t('select_item', { name: row.original.name }),
          })
        : null,
    enableSorting: false,
    enableHiding: false,
    size: 20,
    minSize: 20,
    maxSize: 20,
  },
  {
    accessorKey: 'name',
    header: ({ column }) => sortableHeader(column, t('admin.settings.entities.name')),
    cell: ({ row }) => {
      const entity = row.original;
      const name = entity.name;
      if (entity.entity_type === 'org') {
        // Org name as clickable link with copy button
        return h('div', { class: 'flex items-center gap-1' }, [
          h(
            'a',
            {
              href: `/orgs/${entity.id}`,
              class: 'entity-link cursor-pointer',
              onClick: (e: Event) => {
                e.preventDefault();
                router.push({ name: 'org', params: { orgId: entity.id } });
              },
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
              'aria-label': t('copy_item', { name }),
              onClick: (e: Event) => {
                e.stopPropagation();
                copy(name, name);
              },
            },
            h(isCopied(name) ? PhCheck : PhCopy, { class: 'h-3 w-3 text-muted-foreground' }),
          ),
        ]);
      } else {
        // User name as editable button with copy button
        return h('div', { class: 'flex items-center gap-1' }, [
          props.canWrite
            ? h(
                'button',
                {
                  class: 'entity-link cursor-pointer',
                  onClick: () => emit('editUser', entity),
                },
                name,
              )
            : h('span', { class: 'font-medium' }, name),
          h(
            'button',
            {
              type: 'button',
              class:
                'row-action inline-flex size-[24px] items-center justify-center -my-1 hover:bg-muted rounded transition-colors',
              title: isCopied(name) ? t('copied') : t('copy'),
              'aria-label': t('copy_item', { name }),
              onClick: (e: Event) => {
                e.stopPropagation();
                copy(name, name);
              },
            },
            h(isCopied(name) ? PhCheck : PhCopy, { class: 'h-3 w-3 text-muted-foreground' }),
          ),
        ]);
      }
    },
    size: 200,
    minSize: 100,
  },
  {
    accessorKey: 'entity_type',
    header: ({ column }) => sortableHeader(column, t('admin.settings.entities.entity_type')),
    cell: ({ row }) => {
      const entity = row.original;
      const label =
        entity.entity_type === 'user' ? t('admin.settings.entities.type_user') : t('admin.settings.entities.type_org');
      return h(Badge, { variant: entity.entity_type === 'user' ? 'outline' : 'secondary' }, () => label);
    },
    filterFn: (row, id, value) => {
      return value.includes(row.getValue(id));
    },
    size: 120,
    minSize: 100,
  },
  {
    accessorKey: 'admin',
    header: () => t('admin.settings.entities.admin_column'),
    cell: ({ row }) => {
      const entity = row.original;
      if (entity.entity_type === 'user' && entity.admin) {
        return h('span', { class: 'inline-flex items-center gap-1' }, [
          h(Icon, { name: 'ph:check', class: 'h-4 w-4 text-status-success' }),
          h('span', { class: 'md:hidden' }, t('admin.settings.entities.admin_column')),
        ]);
      }
      return '';
    },
    filterFn: (row, _id, value: boolean) => {
      // If filter is off (false or undefined), show all
      if (!value) return true;
      // If filter is on (true), only show admin users
      const entity = row.original;
      return entity.entity_type === 'user' && entity.admin === true;
    },
    size: 100,
    minSize: 80,
  },
  {
    id: 'roles',
    header: () => t('admin.settings.users.roles'),
    cell: ({ row }) => {
      const entity = row.original;
      if (!isUserEntity(entity) || !entity.roles?.length) return '';
      return h(
        'div',
        { class: 'flex flex-wrap gap-1' },
        entity.roles.map((role) =>
          h(
            Badge,
            { variant: 'outline', class: 'text-xs' },
            () => roleTexts.value[role as InstanceRole]?.label ?? role,
          ),
        ),
      );
    },
    enableSorting: false,
    size: 180,
    minSize: 100,
  },
  {
    id: 'forge',
    header: () => t('admin.settings.entities.forge'),
    cell: ({ row }) => {
      const entity = row.original;
      if (!primaryForge.value) return null;
      const forgeUrl = getEntityForgeUrl(entity);
      if (!forgeUrl) return null;
      return h(
        'a',
        {
          href: forgeUrl,
          target: '_blank',
          'aria-label': t('admin.settings.entities.open_in_forge', { name: entity.name }),
          title: t('admin.settings.entities.open_in_forge', { name: entity.name }),
          class: 'inline-flex items-center justify-center size-[24px] hover:opacity-80 transition-opacity',
        },
        h(Icon, { name: getForgeIconName(primaryForge.value), class: 'h-4 w-4' }),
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
      const entity = row.original;
      // Without write access a user row has no actions; an org row can still be viewed.
      if (entity.entity_type === 'user' && !props.canWrite) return '';

      return h(RowActions, {
        name: entity.name,
        actions: [
          ...(entity.entity_type === 'user'
            ? [
                {
                  label: t('admin.settings.entities.edit'),
                  icon: 'edit' as const,
                  onSelect: () => emit('editUser', entity),
                },
              ]
            : []),
          isUserEntity(entity)
            ? {
                label: t('admin.settings.users.edit_roles'),
                icon: 'user' as const,
                onSelect: () => (rolesUser.value = entity),
              }
            : {
                label: t('admin.settings.entities.view'),
                icon: 'chevron-right' as const,
                onSelect: () => router.push({ name: 'org', params: { orgId: entity.id } }),
              },
          ...(canDeleteEntity(entity)
            ? [
                {
                  label: t('delete'),
                  icon: 'trash' as const,
                  destructive: true,
                  onSelect: () => handleSingleDelete(entity),
                },
              ]
            : []),
        ],
      });
    },
  },
];

const table = useTable({
  // Selection follows the record, so a page change or search cannot retarget a bulk action.
  getRowId: (row: Entity) => `${row.entity_type}:${row.id}`,
  features: dataTableFeatures,
  get data() {
    return props.entities || [];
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

function confirmBulkDelete() {
  const selected = table.getFilteredSelectedRowModel().rows.map((row) => row.original);
  emit('bulkDelete', selected);
  table.resetRowSelection();
}

function handleBulkToggleAdmin() {
  const selected = table.getFilteredSelectedRowModel().rows.map((row) => row.original);
  const users = selected.filter(isUserEntity);
  emit('bulkToggleAdmin', users);
  table.resetRowSelection();
}

const canDeleteSelection = computed(() =>
  table.getFilteredSelectedRowModel().rows.every((row) => canDeleteEntity(row.original)),
);

const hasSelectedUsers = computed(() => {
  const selected = table.getFilteredSelectedRowModel().rows.map((row) => row.original);
  return selected.some(isUserEntity);
});

function toggleEntityType(type: string, checked: boolean) {
  if (checked) {
    if (!selectedEntityTypes.value.includes(type)) {
      selectedEntityTypes.value.push(type);
    }
  } else {
    const index = selectedEntityTypes.value.indexOf(type);
    if (index > -1) {
      selectedEntityTypes.value.splice(index, 1);
    }
  }

  if (selectedEntityTypes.value.length > 0) {
    table.getColumn('entity_type')?.setFilterValue(selectedEntityTypes.value);
  } else {
    table.getColumn('entity_type')?.setFilterValue(undefined);
  }
}

function clearEntityTypeFilter() {
  selectedEntityTypes.value = [];
  table.getColumn('entity_type')?.setFilterValue(undefined);
}

function clearToolbarFilters() {
  clearEntityTypeFilter();
  toggleAdminFilter(false);
}

function toggleAdminFilter(value: boolean) {
  showAdminsOnly.value = value;
  table.getColumn('admin')?.setFilterValue(value ? true : undefined);
}

// Initialize filters from localStorage on mount
onMounted(() => {
  if (selectedEntityTypes.value.length > 0) {
    table.getColumn('entity_type')?.setFilterValue(selectedEntityTypes.value);
  }
  if (showAdminsOnly.value) {
    table.getColumn('admin')?.setFilterValue(true);
  }
});

const filtering = computed(
  () => !!props.searchTerm || selectedEntityTypes.value.length + (showAdminsOnly.value ? 1 : 0) > 0,
);

function clearSearchAndFilters() {
  clearToolbarFilters();
  emit('update:searchTerm', '');
}
</script>
