<template>
  <Sidebar side="left" collapsible="icon">
    <nav :aria-label="$t('nav_main')" class="flex min-h-0 flex-1 flex-col">
      <!-- The sidebar heads the page on wider screens, so it carries the brand that a top bar would. -->
      <SidebarHeader class="shrink-0 gap-2 pt-2.5 pb-1">
        <!-- The collapse button stays visible on the icon rail, stacked under the logo, so the sidebar can be expanded again. -->
        <div
          class="flex min-h-8 items-center gap-2 px-1 group-data-[collapsible=icon]:flex-col group-data-[collapsible=icon]:px-0"
        >
          <router-link
            :to="{ name: 'home' }"
            class="flex min-w-0 items-center gap-2 rounded-md hover:opacity-80 transition-opacity"
            :aria-label="$t('repositories.title')"
          >
            <img :src="logoSrc" alt="" class="size-7 shrink-0" />
            <!-- eslint-disable-next-line @intlify/vue-i18n/no-raw-text -->
            <span class="heading-section font-label group-data-[collapsible=icon]:hidden">crow</span>
          </router-link>
          <SidebarTrigger
            v-if="!isMobile"
            :tooltip="isCollapsed ? $t('expand_sidebar') : $t('collapse_sidebar')"
            :aria-label="isCollapsed ? $t('expand_sidebar') : $t('collapse_sidebar')"
            :aria-expanded="!isCollapsed"
            class="ml-auto group-data-[collapsible=icon]:ml-0"
          >
            <template #tooltip>
              <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
              <span class="flex items-center gap-2">
                <span>{{ isCollapsed ? $t('expand_sidebar') : $t('collapse_sidebar') }}</span>
                <span class="flex items-center gap-0.5" aria-hidden="true">
                  <Kbd v-if="isMac">⌘</Kbd>
                  <Kbd v-else>Ctrl</Kbd>
                  <Kbd>B</Kbd>
                </span>
              </span>
              <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
            </template>
          </SidebarTrigger>
        </div>
        <SidebarMenu v-if="user">
          <SidebarMenuItem>
            <SidebarMenuButton
              :tooltip="$t('nav_search')"
              class="bg-sidebar shadow-xs ring-1 ring-input hover:bg-sidebar focus-visible:ring-sidebar-ring"
              @click="openCommandPalette"
            >
              <Icon name="ph:magnifying-glass" class="size-4" />
              <span>{{ $t('nav_search') }}</span>
              <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
              <span v-if="!isMobile" class="ml-auto flex shrink-0 items-center gap-0.5" aria-hidden="true">
                <Kbd v-if="isMac">⌘</Kbd>
                <Kbd v-else>Ctrl</Kbd>
                <Kbd>K</Kbd>
              </span>
              <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>

      <SidebarContent ref="sidebarContent" class="gap-2 py-3">
        <template v-if="user">
          <template v-for="group in isCollapsed ? navGroups : foldableGroups" :key="group.id">
            <Collapsible
              :open="isCollapsed || isGroupOpen(group.id)"
              :disabled="isCollapsed"
              class="group/collapsible"
              @update:open="(open) => setGroupOpen(group.id, open)"
            >
              <SidebarGroup class="px-2 py-0 group-data-[collapsible=icon]:px-1">
                <SidebarGroupLabel as-child>
                  <CollapsibleTrigger
                    class="w-full cursor-pointer hover:bg-sidebar-accent/70 hover:text-sidebar-accent-foreground"
                  >
                    <span class="flex min-w-0 items-center" :class="{ 'brand-mark': group.items.some(isActive) }"
                      ><span class="truncate">{{ group.label }}</span></span
                    >
                    <span
                      v-if="!isGroupOpen(group.id) && group.items.some(isActive)"
                      class="ml-2 size-1.5 shrink-0 rounded-full bg-sidebar-primary"
                      data-testid="folded-active-marker"
                      aria-hidden="true"
                    />
                    <Icon
                      name="chevron-down"
                      class="ml-auto transition-transform duration-200 group-data-[state=closed]/collapsible:-rotate-90"
                    />
                  </CollapsibleTrigger>
                </SidebarGroupLabel>
                <CollapsibleContent
                  class="overflow-hidden data-[state=closed]:animate-collapsible-up data-[state=open]:animate-collapsible-down"
                  @animationend="revealItemIn($event.currentTarget as HTMLElement)"
                >
                  <SidebarGroupContent>
                    <SidebarMenu>
                      <SidebarMenuItem v-for="item in group.items" :key="item.to">
                        <SidebarMenuButton
                          as-child
                          class="scroll-my-2"
                          :tooltip="item.label"
                          :is-active="isActive(item)"
                        >
                          <router-link :to="{ name: item.to }">
                            <Icon :name="item.icon" class="size-4" />
                            <span>{{ item.label }}</span>
                          </router-link>
                        </SidebarMenuButton>
                      </SidebarMenuItem>
                    </SidebarMenu>
                  </SidebarGroupContent>
                </CollapsibleContent>
              </SidebarGroup>
            </Collapsible>
          </template>
        </template>

        <!-- The icon rail has no room for every admin page, so they open beside it. -->
        <template v-if="isCollapsed && adminItems.length > 0">
          <SidebarGroup
            class="mx-2 w-auto rounded-lg bg-sidebar-accent/25 p-1.5 group-data-[collapsible=icon]:mx-1 group-data-[collapsible=icon]:px-1"
          >
            <SidebarMenu>
              <SidebarMenuItem>
                <DropdownMenu>
                  <DropdownMenuTrigger as-child>
                    <SidebarMenuButton
                      :tooltip="$t('admin.settings.sidebar_title')"
                      :is-active="adminItems.some(isActive)"
                    >
                      <Icon name="settings" class="size-4" />
                      <span>{{ $t('admin.settings.sidebar_title') }}</span>
                    </SidebarMenuButton>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent side="right" align="end" class="min-w-48">
                    <DropdownMenuLabel>{{ $t('admin.settings.sidebar_title') }}</DropdownMenuLabel>
                    <DropdownMenuItem v-for="item in adminItems" :key="item.to" as-child>
                      <router-link :to="{ name: item.to }" :class="{ 'bg-accent': isActive(item) }">
                        <Icon :name="item.icon" class="size-4" />
                        <span>{{ item.label }}</span>
                      </router-link>
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroup>
        </template>
      </SidebarContent>

      <!-- The queue says what each count means, then the account; on a phone the top bar carries both. -->
      <template v-if="user && !isMobile">
        <QueueSummary />
        <SidebarFooter class="gap-1 px-2 pt-1 pb-0">
          <div class="flex items-center gap-1 group-data-[collapsible=icon]:flex-col">
            <SidebarMenu class="min-w-0 flex-1">
              <SidebarMenuItem>
                <UserMenu variant="row" />
              </SidebarMenuItem>
            </SidebarMenu>
            <ForgeAuthStatus />
            <WatchBell />
          </div>
        </SidebarFooter>
      </template>
      <!-- Signed out, the account slot offers the login instead, so the desktop shell is never a dead end. -->
      <SidebarFooter v-else-if="!user && !isMobile" class="px-2 pt-1 pb-0">
        <SidebarMenu>
          <SidebarMenuItem>
            <UserMenu variant="row" />
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>

      <!-- Links share a row and the version takes one line, because every pixel here comes off the navigation above. -->
      <SidebarFooter class="gap-1 border-t border-sidebar-border/70 px-2 py-2.5">
        <SidebarMenu class="flex-row justify-between text-sidebar-foreground/80 group-data-[collapsible=icon]:flex-col">
          <SidebarMenuItem>
            <SidebarMenuButton as-child size="sm" :tooltip="$t('docs')">
              <a href="https://docs.crowci.com/" target="_blank">
                <Icon name="ph:book-open" class="size-4" />
                <span>{{ $t('docs') }}</span>
              </a>
            </SidebarMenuButton>
          </SidebarMenuItem>

          <SidebarMenuItem v-if="enableSwagger">
            <SidebarMenuButton as-child size="sm" :tooltip="$t('api')">
              <a :href="apiUrl" target="_blank">
                <Icon name="ph:code" class="size-4" />
                <span>{{ $t('api') }}</span>
              </a>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>

        <!-- eslint-disable @intlify/vue-i18n/no-raw-text -->
        <a
          href="https://codefloe.com/crowci/crow"
          target="_blank"
          :title="`Crow ${versionInfo?.current || config.version}`"
          class="flex min-w-0 justify-between gap-3 rounded-md px-2.5 text-xs whitespace-nowrap text-muted-foreground hover:text-foreground group-data-[collapsible=icon]:hidden"
        >
          <span class="min-w-0 truncate">{{ versionInfo?.current || config.version }}</span>
          <span v-if="config.buildDate" class="shrink-0">{{ formattedBuildDate }}</span>
        </a>
        <!-- eslint-enable @intlify/vue-i18n/no-raw-text -->
      </SidebarFooter>
    </nav>
    <SidebarRail v-if="!isMobile" :title="$t('toggle_sidebar')" :aria-label="$t('toggle_sidebar')" />
  </Sidebar>
</template>

<script setup lang="ts">
import { useStorage } from '@vueuse/core';
import { computed, nextTick, onMounted, useTemplateRef, watch } from 'vue';
import type { ComponentPublicInstance } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';

import type { IconNames } from '~/components/atomic/Icon.types';
import Icon from '~/components/atomic/Icon.vue';

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '~/components/ui/collapsible';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import CrowLogoPng from '~/assets/logo-dark.png';
import CrowLogoDarkPng from '~/assets/logo.png';
import QueueSummary from '~/components/layout/QueueSummary.vue';
import ForgeAuthStatus from '~/components/layout/header/ForgeAuthStatus.vue';
import UserMenu from '~/components/layout/header/UserMenu.vue';
import WatchBell from '~/components/layout/header/WatchBell.vue';
import Kbd from '~/components/ui/kbd/Kbd.vue';
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
} from '~/components/ui/sidebar';
import useAuthentication from '~/compositions/useAuthentication';
import { useCommandPalette } from '~/compositions/useCommandPalette';
import useConfig from '~/compositions/useConfig';
import usePermissions, { adminAreaPermissions } from '~/compositions/usePermissions';
import { NAV_ICONS } from '~/lib/nav-icons';
import { useTheme } from '~/compositions/useTheme';
import { useVersion } from '~/compositions/useVersion';

const config = useConfig();
const { user } = useAuthentication();
const { theme } = useTheme();
const logoSrc = computed(() => (theme.value === 'dark' ? CrowLogoPng : CrowLogoDarkPng));
const { canAny, canSee } = usePermissions();
const { t } = useI18n();
const versionInfo = useVersion();
const { toggle: toggleCommandPalette } = useCommandPalette();
const { isMobile, isNarrow, openMobile, state, setOpen, setOpenMobile } = useSidebar();
const isCollapsed = computed(() => state.value === 'collapsed' && !isMobile.value);
const route = useRoute();

interface NavItem {
  to: string;
  label: string;
  icon: IconNames;
  // Routes of the section besides `to`, so its entry stays marked on child pages.
  sections?: string[];
}

interface NavGroup {
  id: string;
  label: string;
  items: NavItem[];
}

const navGroups = computed<NavGroup[]>(() => [
  {
    id: 'ci-cd',
    label: t('nav_ci_cd'),
    items: [
      { to: 'repos', label: t('repositories.title'), icon: NAV_ICONS.repos, sections: ['repo', 'org'] },
      {
        to: 'agents',
        label: t('admin.settings.agents.agents'),
        icon: NAV_ICONS.agents,
        sections: ['admin-agent-detail', 'user-agents', 'user-global-agents'],
      },
      {
        to: 'autoscalers',
        label: t('admin.settings.autoscalers.autoscalers'),
        icon: NAV_ICONS.autoscalers,
        sections: ['admin-autoscaler-detail'],
      },
    ],
  },
  {
    id: 'credentials',
    label: t('nav_credentials'),
    items: [
      { to: 'user-secrets', label: t('nav_my_secrets'), icon: NAV_ICONS['user-secrets'] },
      { to: 'user-registries', label: t('nav_my_registries'), icon: NAV_ICONS['user-registries'] },
      { to: 'user-access-tokens', label: t('access_tokens.title'), icon: NAV_ICONS['user-access-tokens'] },
    ],
  },
  {
    id: 'general',
    label: t('nav_general'),
    items: [
      { to: 'user-crons', label: t('nav_all_crons'), icon: NAV_ICONS['user-crons'] },
      { to: 'user-watching', label: t('nav_all_watches'), icon: NAV_ICONS['user-watching'] },
      { to: 'user-metrics', label: t('metrics.title'), icon: NAV_ICONS['user-metrics'] },
      { to: 'user-integrations', label: t('integrations.title'), icon: NAV_ICONS['user-integrations'] },
    ],
  },
]);

const adminNavItems = computed<NavItem[]>(() => [
  {
    to: 'admin-settings-maintenance',
    label: t('admin.settings.maintenance.maintenance'),
    icon: NAV_ICONS['admin-settings-maintenance'],
  },
  { to: 'admin-settings-secrets', label: t('nav_global_secrets'), icon: NAV_ICONS['admin-settings-secrets'] },
  { to: 'admin-settings-registries', label: t('nav_global_registries'), icon: NAV_ICONS['admin-settings-registries'] },
  { to: 'admin-settings-repos', label: t('admin.settings.repos.repos'), icon: NAV_ICONS['admin-settings-repos'] },
  {
    to: 'admin-settings-entities',
    label: t('admin.settings.entities.title'),
    icon: NAV_ICONS['admin-settings-entities'],
  },
  { to: 'admin-settings-queue', label: t('admin.settings.queue.queue'), icon: NAV_ICONS['admin-settings-queue'] },
  { to: 'admin-settings-caches', label: t('caches.admin.title'), icon: NAV_ICONS['admin-settings-caches'] },
  {
    to: 'admin-settings-notifications',
    label: t('admin.settings.notifications.notifications'),
    icon: NAV_ICONS['admin-settings-notifications'],
  },
]);

const adminItems = computed(() =>
  canAny(adminAreaPermissions) ? adminNavItems.value.filter((item) => canSee(item.to)) : [],
);

const foldableGroups = computed<NavGroup[]>(() =>
  adminItems.value.length > 0
    ? [...navGroups.value, { id: 'admin', label: t('admin.settings.sidebar_title'), items: adminItems.value }]
    : navGroups.value,
);

function routeInSection(section: string): boolean {
  const currentName = route.name?.toString() || '';
  return currentName === section || currentName.startsWith(`${section}-`);
}

function isActive(item: NavItem): boolean {
  return [item.to, ...(item.sections ?? [])].some(routeInSection);
}

// The admin pages stay folded until used.
const closedGroups = useStorage<string[]>('crow:sidebar-closed-groups', ['admin']);

function isGroupOpen(id: string): boolean {
  return !closedGroups.value.includes(id);
}

function setGroupOpen(id: string, open: boolean) {
  if (open === isGroupOpen(id)) return;
  closedGroups.value = open ? closedGroups.value.filter((group) => group !== id) : [...closedGroups.value, id];
}

// A group holding the current page opens, so the page is visible as active.
watch(
  () => route.name,
  () => {
    foldableGroups.value.filter((group) => group.items.some(isActive)).forEach((group) => setGroupOpen(group.id, true));
  },
  { immediate: true },
);

const sidebarContent = useTemplateRef<ComponentPublicInstance>('sidebarContent');

function revealItemIn(container?: HTMLElement) {
  container?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' });
}

// The navigation is taller than short viewports, and the sheet and the expanded rail mount their items late.
async function revealActiveItem() {
  await nextTick();
  revealItemIn(sidebarContent.value?.$el as HTMLElement | undefined);
}

onMounted(revealActiveItem);
watch([() => route.name, openMobile, isCollapsed], revealActiveItem);

// The mobile sheet and a rail expanded on a narrow viewport cover or squeeze the page, so both fold after navigating.
watch(
  () => route.path,
  () => {
    if (isMobile.value) {
      setOpenMobile(false);
    } else if (isNarrow.value) {
      setOpen(false);
    }
  },
);

// Close mobile sidebar and open command palette
function openCommandPalette() {
  if (isMobile.value) {
    setOpenMobile(false);
  }
  toggleCommandPalette();
}
const apiUrl = `${config.rootPath ?? ''}/api/v1/docs`;
const { enableSwagger } = config;

// Detect OS for keyboard shortcut display
const isMac = computed(() => navigator.userAgent.includes('Mac'));

// Format build date if available
const formattedBuildDate = computed(() => {
  if (!config.buildDate) return '';
  try {
    const date = new Date(config.buildDate);
    return date.toLocaleDateString(undefined, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
    });
  } catch {
    return config.buildDate;
  }
});
</script>
