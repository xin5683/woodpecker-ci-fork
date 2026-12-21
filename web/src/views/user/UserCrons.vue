<template>
  <Scaffold>
    <template #title>
      {{ $t('repo.settings.crons.all_crons') }}
    </template>

    <template #headerActions>
      <Button size="sm" @click="cronDialog.open()">
        <Icon name="plus" class="mr-2 h-4 w-4" />
        {{ $t('repo.settings.crons.add') }}
      </Button>
    </template>

    <div class="max-w-8xl mx-auto space-y-4">
      <ListToolbar
        v-model:search="searchTerm"
        :disabled="!!error && !sortedCrons?.length"
        :filter-count="activeFilterCount"
        @clear-filters="clearAllFilters"
      >
        <template #filters>
          <!-- Owner Filter -->
          <DropdownMenu v-if="uniqueOwners.length > 1" :modal="false">
            <DropdownMenuTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(selectedOwners.length > 0)">
                <Icon name="user" class="mr-2 h-4 w-4" />
                {{ $t('repo.settings.crons.owner') }}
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
                  :model-value="selectedOwners.includes(owner)"
                  @update:model-value="(value) => toggleOwnerFilter(owner, !!value)"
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
                  :model-value="selectedForges.includes(forge)"
                  @update:model-value="(value) => toggleForgeFilter(forge, !!value)"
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

          <!-- Schedule Type Filter -->
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
              <Button variant="outline" size="sm" :class="filterButtonClass(selectedScheduleTypes.length > 0)">
                <Icon name="ph:clock" class="mr-2 h-4 w-4" />
                {{ $t('repo.settings.crons.schedule.title') }}
                <template v-if="selectedScheduleTypes.length > 0">
                  <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                  <span class="mx-2" aria-hidden="true">|</span>
                  <Badge variant="secondary" class="rounded-sm px-1 font-normal">
                    {{ selectedScheduleTypes.length }}
                  </Badge>
                </template>
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent class="w-[180px]" align="start">
              <DropdownMenuCheckboxItem
                v-for="scheduleType in scheduleTypes"
                :key="scheduleType.value"
                :model-value="selectedScheduleTypes.includes(scheduleType.value)"
                @update:model-value="(value) => toggleScheduleTypeFilter(scheduleType.value, !!value)"
              >
                {{ scheduleType.label }}
              </DropdownMenuCheckboxItem>
              <template v-if="selectedScheduleTypes.length > 0">
                <DropdownMenuSeparator />
                <DropdownMenuItem @click="clearScheduleTypeFilters">
                  {{ $t('clear_filters') }}
                </DropdownMenuItem>
              </template>
            </DropdownMenuContent>
          </DropdownMenu>
        </template>
        <template #view>
          <ColumnsMenu :columns="toggleableColumns" />
        </template>
      </ListToolbar>

      <!-- Bulk Actions Toolbar -->
      <Transition
        enter-active-class="transition-all duration-300 ease-out"
        enter-from-class="opacity-0 -translate-y-2"
        enter-to-class="opacity-100 translate-y-0"
        leave-active-class="transition-all duration-200 ease-in"
        leave-from-class="opacity-100 translate-y-0"
        leave-to-class="opacity-0 -translate-y-2"
      >
        <div v-if="selectedCrons.length > 0" class="sticky top-4 z-20 mb-2 backdrop-blur-md px-2">
          <Card class="max-w-2xl mx-auto p-0">
            <CardContent class="p-3 relative">
              <Button variant="ghost" size="icon-sm" class="absolute top-2 right-2" @click="clearSelection">
                <Icon name="close" class="h-4 w-4" />
              </Button>
              <div class="flex flex-col sm:flex-row items-center justify-between gap-3 pr-8">
                <span class="text-xs sm:text-sm font-medium">
                  {{ $t('repo.settings.crons.selected_count', { count: selectedCrons.length }) }}
                </span>
                <div class="flex gap-2">
                  <!-- Bulk Run Button -->
                  <Button size="sm" :disabled="isBulkRunning" @click="handleBulkRun">
                    <Icon v-if="isBulkRunning" name="spinner" class="h-4 w-4 mr-2 animate-spin" />
                    <Icon v-else name="play-outline" class="h-4 w-4 mr-2" />
                    {{ $t('repo.settings.crons.run_selected') }}
                  </Button>

                  <!-- Bulk Delete Button with Confirmation -->
                  <AlertDialog v-model:open="showBulkDeleteDialog">
                    <AlertDialogTrigger as-child>
                      <Button variant="destructive-outline" size="sm" :disabled="isBulkDeleting">
                        <Icon v-if="isBulkDeleting" name="spinner" class="h-4 w-4 mr-2 animate-spin" />
                        <Icon v-else name="trash" class="h-4 w-4 mr-2" />
                        {{ $t('repo.settings.crons.delete_selected') }}
                      </Button>
                    </AlertDialogTrigger>
                    <AlertDialogContent class="bg-background text-foreground">
                      <AlertDialogHeader>
                        <AlertDialogTitle class="text-foreground">
                          {{ $t('repo.settings.crons.bulk_delete_title') }}
                        </AlertDialogTitle>
                        <AlertDialogDescription class="text-muted-foreground">
                          {{ $t('repo.settings.crons.bulk_delete_confirm', { count: selectedCrons.length }) }}
                        </AlertDialogDescription>
                      </AlertDialogHeader>
                      <AlertDialogFooter>
                        <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
                        <AlertDialogAction variant="destructive" :action="handleBulkDelete">
                          {{ $t('repo.settings.crons.delete') }}
                        </AlertDialogAction>
                      </AlertDialogFooter>
                    </AlertDialogContent>
                  </AlertDialog>
                </div>
              </div>
            </CardContent>
          </Card>
        </div>
      </Transition>

      <!-- Data Table -->
      <PageState
        :loading="loading"
        :error="error"
        :empty="!sortedCrons?.length"
        :error-title="$t('repo.settings.crons.load_failed')"
        @retry="resetPage"
      >
        <template #empty>
          <EmptyState icon="ph:clock" :title="$t('repo.settings.crons.none')">
            <Button size="sm" @click="cronDialog.open()">{{ $t('repo.settings.crons.add') }}</Button>
          </EmptyState>
        </template>
        <div class="rounded-md border">
          <Table ref="tableRef" stacked class="table-fixed">
            <TableHeader>
              <TableRow>
                <TableHead class="w-10">
                  <Checkbox
                    :aria-label="$t('select_all')"
                    :checked="isAllSelected ? true : isPartiallySelected ? 'indeterminate' : false"
                    @update:checked="toggleSelectAll"
                  />
                </TableHead>
                <TableHead class="w-56 min-w-40" sortable :sorted="sortedBy('name')" @sort="toggleSort('name')">{{
                  $t('repo.settings.crons.name.name')
                }}</TableHead>
                <TableHead
                  class="w-56 min-w-40"
                  sortable
                  :sorted="sortedBy('repo_name')"
                  @sort="toggleSort('repo_name')"
                  >{{ $t('repo.settings.crons.repo') }}</TableHead
                >
                <TableHead v-if="showForgeColumn" class="w-36 min-w-28">
                  {{ $t('forge') }}
                </TableHead>
                <TableHead
                  class="w-52 min-w-40"
                  sortable
                  :sorted="sortedBy('schedule')"
                  @sort="toggleSort('schedule')"
                  >{{ $t('repo.settings.crons.schedule.title') }}</TableHead
                >
                <TableHead v-if="visibleColumns.includes('branch')" class="w-28 min-w-20">{{
                  $t('repo.settings.crons.branch.title')
                }}</TableHead>
                <TableHead
                  v-if="visibleColumns.includes('next_exec')"
                  class="w-40 min-w-32"
                  sortable
                  :sorted="sortedBy('next_exec')"
                  @sort="toggleSort('next_exec')"
                  >{{ $t('repo.settings.crons.next_exec') }}</TableHead
                >
                <TableHead v-if="visibleColumns.includes('recent_runs')" class="w-28 min-w-24">{{
                  $t('repo.settings.crons.recent_runs')
                }}</TableHead>
                <TableHead class="w-28 min-w-24"
                  ><span class="sr-only">{{ $t('actions') }}</span></TableHead
                >
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow
                v-for="cron in sortedCrons"
                :key="cron.id"
                class="cursor-pointer hover:bg-muted/50"
                :class="{ 'bg-primary/5': selectedCronIds.has(cron.id) }"
                @click="navigateToCron(cron)"
              >
                <TableCell class="w-10" :data-stacked="stackedCellRole('select', 'name')" @click.stop>
                  <Checkbox
                    :aria-label="$t('select_item', { name: cron.name })"
                    :checked="selectedCronIds.has(cron.id)"
                    @update:checked="() => toggleCronSelection(cron)"
                  />
                </TableCell>
                <TableCell
                  class="font-medium overflow-visible"
                  :title="cron.name"
                  :data-stacked="stackedCellRole('name', 'name')"
                >
                  <div class="flex items-center gap-1">
                    <TooltipProvider v-if="cron.disabled || cron.fail_count > 0">
                      <Tooltip>
                        <TooltipTrigger as-child>
                          <Icon
                            :name="cron.disabled ? 'ph:x-circle' : 'ph:warning'"
                            class="size-4 shrink-0"
                            :class="cron.disabled ? 'text-destructive' : 'text-warning'"
                          />
                        </TooltipTrigger>
                        <TooltipContent side="right" class="max-w-xs">
                          <p v-if="cron.disabled">
                            {{ $t('repo.settings.crons.disabled_tooltip', { count: cron.fail_count }) }}
                          </p>
                          <p v-else>
                            {{ $t('repo.settings.crons.failing_tooltip', { count: cron.fail_count }) }}
                          </p>
                          <p v-if="cron.fail_msg" class="mt-1 text-xs text-muted-foreground font-mono break-all">
                            {{ cron.fail_msg }}
                          </p>
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                    <span class="truncate min-w-0">{{ cron.name }}</span>
                    <TooltipProvider>
                      <Tooltip>
                        <TooltipTrigger as-child>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            class="row-action size-[24px] shrink-0"
                            :aria-label="$t('copy')"
                            @click.stop="copy(cron.name, `name-${cron.id}`)"
                          >
                            <Icon :name="isCopied(`name-${cron.id}`) ? 'ph:check' : 'ph:copy'" class="h-3 w-3" />
                          </Button>
                        </TooltipTrigger>
                        <TooltipContent>
                          <p>{{ isCopied(`name-${cron.id}`) ? $t('copied') : $t('copy') }}</p>
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                  </div>
                </TableCell>
                <TableCell
                  class="overflow-visible"
                  :title="cron.repo_name"
                  :data-stacked="stackedCellRole('repo', 'name')"
                >
                  <div class="flex items-center gap-1">
                    <span class="truncate min-w-0 flex-1">{{ cron.repo_name }}</span>
                    <TooltipProvider>
                      <Tooltip>
                        <TooltipTrigger as-child>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            class="size-[24px] shrink-0"
                            :aria-label="$t('copy')"
                            @click.stop="copy(cron.repo_name, `repo-${cron.id}`)"
                          >
                            <Icon :name="isCopied(`repo-${cron.id}`) ? 'ph:check' : 'ph:copy'" class="h-3 w-3" />
                          </Button>
                        </TooltipTrigger>
                        <TooltipContent>
                          <p>{{ isCopied(`repo-${cron.id}`) ? $t('copied') : $t('copy') }}</p>
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                  </div>
                </TableCell>
                <TableCell
                  v-if="showForgeColumn"
                  :title="cron.forge_name"
                  :data-stacked="stackedCellRole('forge', 'name')"
                >
                  <div v-if="cron.forge_name" class="flex items-center gap-1.5">
                    <img
                      v-if="getForgeCustomIconUrl(cron.forge_icon)"
                      :src="getForgeCustomIconUrl(cron.forge_icon)!"
                      class="h-4 w-4"
                      alt=""
                    />
                    <Icon
                      v-else
                      :name="getForgeIconName(cron.forge_icon, cron.forge_type, cron.forge_name)"
                      class="h-4 w-4 shrink-0 text-muted-foreground"
                    />
                    <span class="text-sm text-muted-foreground truncate">{{ cron.forge_name }}</span>
                  </div>
                  <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                  <span v-else class="text-muted-foreground">—</span>
                </TableCell>
                <TableCell :data-stacked="stackedCellRole('schedule', 'name')">
                  <CronSchedule :schedule="cron.schedule" />
                </TableCell>
                <TableCell
                  v-if="visibleColumns.includes('branch')"
                  :data-stacked="stackedCellRole('branch', 'name')"
                  :title="cron.branch || cron.repo_default_branch || $t('repo.settings.crons.branch.default')"
                >
                  <span class="text-sm">{{
                    cron.branch || cron.repo_default_branch || $t('repo.settings.crons.branch.default')
                  }}</span>
                </TableCell>
                <TableCell
                  v-if="visibleColumns.includes('next_exec')"
                  :data-stacked="stackedCellRole('next_exec', 'name')"
                  :title="
                    cron.next_exec && cron.next_exec > 0
                      ? date.toLocaleString(new Date(cron.next_exec * 1000))
                      : undefined
                  "
                >
                  <span v-if="cron.next_exec && cron.next_exec > 0" class="text-sm font-mono">
                    {{ date.toLocaleString(new Date(cron.next_exec * 1000)) }}
                  </span>
                  <span v-else class="text-muted-foreground text-sm">
                    {{ $t('repo.settings.crons.not_executed_yet') }}
                  </span>
                </TableCell>
                <TableCell
                  v-if="visibleColumns.includes('recent_runs')"
                  class="overflow-hidden"
                  :data-stacked="stackedCellRole('recent_runs', 'name')"
                  @click.stop
                >
                  <div
                    v-if="cronRecentRuns[cron.id]?.length"
                    class="flex items-center gap-1 max-w-full overflow-hidden"
                  >
                    <router-link
                      v-for="pipeline in cronRecentRuns[cron.id].slice(0, 5)"
                      :key="pipeline.id"
                      :to="{ name: 'repo-pipeline', params: { repoId: cron.repo_id, pipelineId: pipeline.number } }"
                      class="hover:scale-125 transition-all hover:drop-shadow-md rounded-full p-0.5 hover:bg-accent"
                    >
                      <PipelineStatusIcon
                        :status="pipeline.status"
                        :title="`#${pipeline.number} - ${date.toLocaleString(new Date(pipeline.created * 1000))}`"
                        class="size-4"
                      />
                    </router-link>
                  </div>
                  <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
                  <span v-else class="text-muted-foreground text-sm" aria-hidden="true">—</span>
                </TableCell>
                <TableCell
                  class="text-right overflow-visible"
                  :data-stacked="stackedCellRole('actions', 'name')"
                  @click.stop
                >
                  <RowActions
                    :name="cron.name"
                    :loading="isDeleting"
                    :inline="{
                      label: $t('repo.settings.crons.run'),
                      icon: 'play-outline',
                      onSelect: () => runCron(cron),
                    }"
                    :actions="[
                      { label: $t('repo.settings.crons.edit'), icon: 'edit', onSelect: () => editCron(cron) },
                      {
                        label: $t('repo.settings.crons.delete'),
                        icon: 'trash',
                        destructive: true,
                        disabled: isDeleting,
                        onSelect: () => (cronToDelete = cron),
                      },
                    ]"
                  />
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>
      </PageState>
    </div>

    <!-- Edit Dialog -->
    <Dialog :open="isEditDialogOpen" @update:open="(open) => !isSaving && (isEditDialogOpen = open)">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{{ $t('repo.settings.crons.edit') }}</DialogTitle>
        </DialogHeader>
        <form class="space-y-4" @submit.prevent="saveCron">
          <div class="space-y-2">
            <Label for="cron-name">{{ $t('repo.settings.crons.name.name') }}</Label>
            <Input
              id="cron-name"
              v-model="editingCron.name"
              :placeholder="$t('repo.settings.crons.name.placeholder')"
              required
            />
          </div>
          <div class="space-y-2">
            <Label for="cron-branch">{{ $t('repo.settings.crons.branch.title') }}</Label>
            <Input
              id="cron-branch"
              v-model="editingCron.branch"
              :placeholder="$t('repo.settings.crons.branch.placeholder')"
            />
          </div>
          <div class="space-y-2">
            <div class="flex items-center gap-2">
              <Label for="cron-schedule">{{ $t('repo.settings.crons.schedule.title') }}</Label>
              <a
                href="https://pkg.go.dev/github.com/gdgvda/cron#hdr-CRON_Expression_Format"
                target="_blank"
                rel="noopener noreferrer"
                class="text-xs text-muted-foreground hover:text-foreground"
              >
                <Icon name="ph:arrow-square-out" class="h-3 w-3" />
              </a>
            </div>
            <Input
              id="cron-schedule"
              v-model="editingCron.schedule"
              :placeholder="$t('repo.settings.crons.schedule.placeholder')"
              required
            />
            <CronScheduleHint :schedule="editingCron.schedule" />
            <p class="text-xs text-muted-foreground">
              {{ $t('repo.settings.crons.timezone_note') }}
            </p>
            <FormErrorAlert :error="saveError" />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" :disabled="isSaving" @click="isEditDialogOpen = false">
              {{ $t('cancel') }}
            </Button>
            <Button type="submit" :disabled="isSaving">
              <Icon v-if="isSaving" name="spinner" class="mr-2 h-4 w-4 animate-spin" />
              {{ $t('repo.settings.crons.save') }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <AlertDialog :open="!!cronToDelete" @update:open="(open) => !open && (cronToDelete = undefined)">
      <AlertDialogContent class="bg-background text-foreground">
        <AlertDialogHeader>
          <AlertDialogTitle class="text-foreground">{{ $t('repo.settings.crons.delete') }}</AlertDialogTitle>
          <AlertDialogDescription class="text-muted-foreground">
            {{ $t('repo.settings.crons.delete_confirm', { name: cronToDelete?.name }) }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('cancel') }}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" :action="() => cronToDelete && deleteCronAction(cronToDelete)">
            {{ $t('repo.settings.crons.delete') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </Scaffold>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import Icon from '~/components/atomic/Icon.vue';
import EmptyState from '~/components/layout/EmptyState.vue';
import ColumnsMenu from '~/components/layout/ColumnsMenu.vue';
import FormErrorAlert from '~/components/layout/FormErrorAlert.vue';
import ListToolbar from '~/components/layout/ListToolbar.vue';
import PageState from '~/components/layout/PageState.vue';
import RowActions from '~/components/layout/RowActions.vue';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import { announce } from '~/lib/announce';
import { filterButtonClass } from '~/lib/utils';
import type { IconNames } from '~/components/atomic/Icon.types';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';
import Scaffold from '~/components/layout/scaffold/Scaffold.vue';
import CronSchedule from '~/components/repo/cron/CronSchedule.vue';
import CronScheduleHint from '~/components/repo/cron/CronScheduleHint.vue';
import PipelineStatusIcon from '~/components/repo/pipeline/PipelineStatusIcon.vue';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '~/components/ui/alert-dialog';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import { Card, CardContent } from '~/components/ui/card';
import { Checkbox } from '~/components/ui/checkbox';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import { Input } from '~/components/ui/input';
import { Label } from '~/components/ui/label';
import { stackedCellRole, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '~/components/ui/table';
import useApiClient from '~/compositions/useApiClient';
import { useAsyncAction } from '~/compositions/useAsyncAction';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useDate } from '~/compositions/useDate';
import { useForges } from '~/compositions/useForges';
import { useGlobalDialogs } from '~/compositions/useGlobalDialogs';
import { useLoadingOverlay } from '~/compositions/useLoadingOverlay';
import useNotifications from '~/compositions/useNotifications';
import { usePagination } from '~/compositions/usePaginate';
import { useResizableColumns } from '~/compositions/useResizableColumns';
import type { CronWithRepo, Pipeline } from '~/lib/api/types';

interface SortConfig {
  key: string;
  direction: 'asc' | 'desc';
}

const apiClient = useApiClient();
const notifications = useNotifications();
const overlay = useLoadingOverlay();
const { t } = useI18n();
const router = useRouter();
const date = useDate();
const { cronDialog } = useGlobalDialogs();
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

// Helper to get forge icon name from cron's forge info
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

// Helper to get forge icon name from forge hostname for filter display
/* eslint-disable ts/no-use-before-define -- crons is defined via usePagination, function is only called after that */
function getForgeIconForName(forgeName: string): IconNames {
  // Check if any cron in the list matches this name and has icon info
  if (crons.value) {
    const cron = crons.value.find((c) => c.forge_name === forgeName);
    if (cron) {
      return getForgeIconName(cron.forge_icon, cron.forge_type, cron.forge_name);
    }
  }
  return 'repo';
}
/* eslint-enable ts/no-use-before-define */

const { isActive: isCopied, copy } = useActionFeedback();

const searchTerm = ref('');
const selectedOwners = ref<string[]>([]);
const selectedScheduleTypes = ref<string[]>([]);
const selectedForges = ref<string[]>([]);
const cronToDelete = ref<CronWithRepo>();
const isEditDialogOpen = ref(false);
const editingCron = ref<Partial<CronWithRepo>>({});
const sortConfig = ref<SortConfig>({ key: 'name', direction: 'asc' });
const cronRecentRuns = ref<Record<number, Pipeline[]>>({});
const tableRef = ref<InstanceType<typeof Table> | null>(null);

// Selection state
const selectedCronIds = ref<Set<number>>(new Set());
const showBulkDeleteDialog = ref(false);

// Column visibility (branch and recent_runs hidden by default to prevent mobile overflow)
const visibleColumns = ref<string[]>(['next_exec']);
const toggleableColumns = computed(() =>
  [
    { id: 'branch', label: t('repo.settings.crons.branch.title') },
    { id: 'next_exec', label: t('repo.settings.crons.next_exec') },
    { id: 'recent_runs', label: t('repo.settings.crons.recent_runs') },
  ].map((column) => ({
    ...column,
    visible: visibleColumns.value.includes(column.id),
    toggle: (visible: boolean) => toggleColumn(column.id, visible),
  })),
);

function toggleColumn(key: string, visible: boolean) {
  if (visible) {
    visibleColumns.value = [...visibleColumns.value, key];
  } else {
    visibleColumns.value = visibleColumns.value.filter((k) => k !== key);
  }
}

// Resizable columns
const { init: initResizableColumns } = useResizableColumns(
  computed(() => (tableRef.value?.$el as HTMLElement) || null),
);

// Schedule type definitions
const scheduleTypes = [
  { value: '@yearly', label: '@yearly' },
  { value: '@monthly', label: '@monthly' },
  { value: '@weekly', label: '@weekly' },
  { value: '@daily', label: '@daily' },
  { value: '@hourly', label: '@hourly' },
  { value: 'custom', label: t('repo.settings.crons.schedule_custom') },
];

// Helper to categorize a schedule
function getScheduleType(schedule: string): string {
  const predefined = ['@yearly', '@monthly', '@weekly', '@daily', '@hourly'];
  if (predefined.includes(schedule)) {
    return schedule;
  }
  return 'custom';
}

async function loadCrons(page: number) {
  return apiClient.getUserCronList({
    page,
  });
}

const { resetPage, data: crons, loading, error } = usePagination(loadCrons, () => !isEditDialogOpen.value);

// Refresh cron list when the global add dialog closes
watch(
  () => cronDialog.isOpen.value,
  async (isOpen, wasOpen) => {
    if (wasOpen && !isOpen) {
      await resetPage();
    }
  },
);

// Computed: unique owners for filter dropdown
const uniqueOwners = computed(() => {
  if (!crons.value) return [];
  // Filter out empty owners and get unique values
  const owners = new Set(crons.value.map((c) => c.repo_owner).filter((o) => o && o.trim()));
  return [...owners].toSorted();
});

// Computed: unique forge names for filter dropdown
const uniqueForgeNames = computed(() => {
  if (!crons.value) return [];
  // Filter out empty forge names and get unique values
  const forgeNames = new Set(crons.value.map((c) => c.forge_name).filter((f): f is string => !!f && f.trim() !== ''));
  return [...forgeNames].toSorted();
});

// Computed: filtered crons based on all filters
const filteredCrons = computed(() => {
  if (!crons.value) return [];

  const search = searchTerm.value.toLowerCase().trim();

  return crons.value.filter((c) => {
    // Search filter (name, repo_name, branch, schedule)
    if (search) {
      const searchableFields = [c.name, c.repo_name, c.repo_owner, c.branch, c.schedule]
        .filter(Boolean)
        .map((f) => f.toLowerCase());
      if (!searchableFields.some((f) => f.includes(search))) {
        return false;
      }
    }
    // Owner filter
    if (selectedOwners.value.length > 0 && !selectedOwners.value.includes(c.repo_owner)) {
      return false;
    }
    // Schedule type filter
    if (selectedScheduleTypes.value.length > 0) {
      const cronScheduleType = getScheduleType(c.schedule);
      if (!selectedScheduleTypes.value.includes(cronScheduleType)) {
        return false;
      }
    }
    // Forge filter
    if (selectedForges.value.length > 0 && (!c.forge_name || !selectedForges.value.includes(c.forge_name))) {
      return false;
    }
    return true;
  });
});

// Computed: sorted crons
const sortedCrons = computed(() => {
  const filtered = [...filteredCrons.value];
  const { key, direction } = sortConfig.value;
  const multiplier = direction === 'asc' ? 1 : -1;

  return filtered.sort((a, b) => {
    let aVal: string | number = '';
    let bVal: string | number = '';

    switch (key) {
      case 'name':
        aVal = a.name.toLowerCase();
        bVal = b.name.toLowerCase();
        break;
      case 'repo_name':
        aVal = a.repo_name.toLowerCase();
        bVal = b.repo_name.toLowerCase();
        break;
      case 'schedule':
        aVal = a.schedule.toLowerCase();
        bVal = b.schedule.toLowerCase();
        break;
      case 'next_exec':
        aVal = a.next_exec || 0;
        bVal = b.next_exec || 0;
        break;
      default:
        return 0;
    }

    if (aVal < bVal) return -1 * multiplier;
    if (aVal > bVal) return 1 * multiplier;
    return 0;
  });
});

const activeFilterCount = computed(
  () => selectedOwners.value.length + selectedForges.value.length + selectedScheduleTypes.value.length,
);

// Selection computed properties
const selectedCrons = computed(() => sortedCrons.value.filter((c) => selectedCronIds.value.has(c.id)));

const isAllSelected = computed(
  () => sortedCrons.value.length > 0 && selectedCronIds.value.size === sortedCrons.value.length,
);

const isPartiallySelected = computed(
  () => selectedCronIds.value.size > 0 && selectedCronIds.value.size < sortedCrons.value.length,
);

// Selection functions
function toggleSelectAll() {
  if (isAllSelected.value) {
    selectedCronIds.value = new Set();
  } else {
    selectedCronIds.value = new Set(sortedCrons.value.map((c) => c.id));
  }
}

function toggleCronSelection(cron: CronWithRepo) {
  const newSet = new Set(selectedCronIds.value);
  if (newSet.has(cron.id)) {
    newSet.delete(cron.id);
  } else {
    newSet.add(cron.id);
  }
  selectedCronIds.value = newSet;
}

function clearSelection() {
  selectedCronIds.value = new Set();
}

// Clear selection when filters change
watch([searchTerm, selectedOwners, selectedScheduleTypes], () => {
  clearSelection();
});

// Clear selection when data reloads
watch(crons, () => {
  clearSelection();
});

function sortedBy(key: string): false | 'asc' | 'desc' {
  return sortConfig.value.key === key ? sortConfig.value.direction : false;
}

// Sort toggle
function toggleSort(key: string) {
  if (sortConfig.value.key === key) {
    sortConfig.value.direction = sortConfig.value.direction === 'asc' ? 'desc' : 'asc';
  } else {
    sortConfig.value = { key, direction: 'asc' };
  }
}

// Owner filter functions
function toggleOwnerFilter(owner: string, value: boolean) {
  if (value) {
    selectedOwners.value = [...selectedOwners.value, owner];
  } else {
    selectedOwners.value = selectedOwners.value.filter((o) => o !== owner);
  }
}

function clearOwnerFilters() {
  selectedOwners.value = [];
}

// Forge filter functions
function toggleForgeFilter(forge: string, value: boolean) {
  if (value) {
    selectedForges.value = [...selectedForges.value, forge];
  } else {
    selectedForges.value = selectedForges.value.filter((f) => f !== forge);
  }
}

function clearForgeFilters() {
  selectedForges.value = [];
}

// Schedule type filter functions
function toggleScheduleTypeFilter(scheduleType: string, value: boolean) {
  if (value) {
    selectedScheduleTypes.value = [...selectedScheduleTypes.value, scheduleType];
  } else {
    selectedScheduleTypes.value = selectedScheduleTypes.value.filter((s) => s !== scheduleType);
  }
}

function clearScheduleTypeFilters() {
  selectedScheduleTypes.value = [];
}

// Clear all filters
function clearAllFilters() {
  searchTerm.value = '';
  selectedOwners.value = [];
  selectedScheduleTypes.value = [];
}

const {
  doSubmit: saveCronAction,
  isLoading: isSaving,
  error: saveError,
} = useAsyncAction(async () => {
  if (!editingCron.value.id || !editingCron.value.repo_id) {
    throw new Error("Unexpected: Can't get cron ID or repo ID");
  }

  await apiClient.updateCron(editingCron.value.repo_id, editingCron.value, { silent: true });

  notifications.notify({ title: t('repo.settings.crons.notify_text_saved'), type: 'success' });

  isEditDialogOpen.value = false;
  editingCron.value = {};
  await resetPage();
});

async function saveCron() {
  await saveCronAction();
}

const { doSubmit: deleteCronAction, isLoading: isDeleting } = useAsyncAction(async (cron: CronWithRepo) => {
  await apiClient.deleteCron(cron.repo_id, cron.id);

  announce(t('repo.settings.crons.notify_text_deleted'));

  await resetPage();
});

// Bulk actions
const { doSubmit: handleBulkDelete, isLoading: isBulkDeleting } = useAsyncAction(async () => {
  let successCount = 0;
  const failedCrons: string[] = [];

  for (const cron of selectedCrons.value) {
    try {
      await apiClient.deleteCron(cron.repo_id, cron.id);
      successCount++;
    } catch {
      failedCrons.push(cron.name);
    }
  }

  if (successCount > 0) {
    notifications.notify({
      title: t('repo.settings.crons.bulk_delete_success', { count: successCount }),
      type: 'success',
    });
  }

  if (failedCrons.length > 0) {
    notifications.notify({
      title: t('notify_title_error'),
      text: t('repo.settings.crons.bulk_delete_failed', { count: failedCrons.length }),
      type: 'error',
    });
  }

  clearSelection();
  showBulkDeleteDialog.value = false;
  await resetPage();
});

const { doSubmit: handleBulkRun, isLoading: isBulkRunning } = useAsyncAction(async () => {
  let successCount = 0;
  const failedCrons: string[] = [];

  await overlay.withOverlay(t('loading_overlay.triggering_cron'), async () => {
    for (const cron of selectedCrons.value) {
      try {
        await apiClient.runCron(cron.repo_id, cron.id);
        successCount++;
      } catch {
        failedCrons.push(cron.name);
      }
    }
  });

  if (successCount > 0) {
    notifications.notify({
      title: t('repo.settings.crons.bulk_run_success', { count: successCount }),
      type: 'success',
    });
  }

  if (failedCrons.length > 0) {
    notifications.notify({
      title: t('notify_title_error'),
      text: t('repo.settings.crons.bulk_run_failed', { count: failedCrons.length }),
      type: 'error',
    });
  }

  clearSelection();
  await resetPage();
});

function editCron(cron: CronWithRepo) {
  editingCron.value = { ...cron };
  saveError.value = undefined;
  isEditDialogOpen.value = true;
}

const { doSubmit: runCronAction } = useAsyncAction(async (cron: CronWithRepo) => {
  const pipeline = await overlay.withOverlay(t('loading_overlay.triggering_cron'), () =>
    apiClient.runCron(cron.repo_id, cron.id),
  );

  if (pipeline && typeof pipeline === 'object' && 'number' in pipeline) {
    await router.push({
      name: 'repo-pipeline',
      params: {
        repoId: cron.repo_id.toString(),
        pipelineId: pipeline.number.toString(),
      },
    });
  } else {
    notifications.notify({ title: t('repo.settings.crons.run_success'), type: 'success' });
  }
});

async function runCron(cron: CronWithRepo) {
  await runCronAction(cron);
}

function navigateToCron(cron: CronWithRepo) {
  router.push({
    name: 'repo-settings-crons',
    params: { repoId: cron.repo_id.toString() },
  });
}

// Fetch recent runs for all crons (grouped by repo)
async function fetchAllRecentRuns() {
  if (!crons.value || crons.value.length === 0) {
    return;
  }

  // Group crons by repo_id
  const cronsByRepo = new Map<number, CronWithRepo[]>();
  for (const cron of crons.value) {
    const existing = cronsByRepo.get(cron.repo_id) || [];
    existing.push(cron);
    cronsByRepo.set(cron.repo_id, existing);
  }

  // Fetch pipelines for each repo in parallel
  const results = await Promise.all(
    Array.from(cronsByRepo.entries(), async ([repoId, repoCrons]) => {
      try {
        const pipelines = await apiClient.getPipelineList(repoId, { page: 1, perPage: 50 }, { silent: true });
        if (!pipelines) return { repoId, repoCrons, pipelines: [] };

        // Filter to cron events only
        const cronPipelines = pipelines.filter((p) => p.event === 'cron');
        return { repoId, repoCrons, pipelines: cronPipelines };
      } catch {
        return { repoId, repoCrons, pipelines: [] };
      }
    }),
  );

  // Match pipelines to crons by name (message field contains cron name)
  const newRecentRuns: Record<number, Pipeline[]> = {};
  for (const { repoCrons, pipelines } of results) {
    // Group pipelines by cron name
    const pipelinesByCronName: Record<string, Pipeline[]> = {};
    for (const pipeline of pipelines) {
      const cronName = pipeline.message || '';
      if (!pipelinesByCronName[cronName]) {
        pipelinesByCronName[cronName] = [];
      }
      pipelinesByCronName[cronName].push(pipeline);
    }

    // Assign to each cron
    for (const cron of repoCrons) {
      const matching = pipelinesByCronName[cron.name] || [];
      if (matching.length > 0) {
        newRecentRuns[cron.id] = matching.slice(0, 5);
      }
    }
  }

  cronRecentRuns.value = newRecentRuns;
}

// Watch for crons changes and fetch recent runs
watch(
  crons,
  async (newCrons) => {
    if (newCrons && newCrons.length > 0) {
      await fetchAllRecentRuns();
      // Initialize resizable columns after table renders
      await nextTick();
      initResizableColumns();
    }
  },
  { immediate: true },
);

useCrowTitle(computed(() => [t('repo.settings.crons.all_crons')]));
</script>
