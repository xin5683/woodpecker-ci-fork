<template>
  <DropdownMenu v-if="user">
    <DropdownMenuTrigger as-child>
      <SidebarMenuButton v-if="variant === 'row'" size="lg" :tooltip="user.login" :aria-label="$t('user_menu')">
        <Avatar class="size-6 rounded-full">
          <AvatarImage v-if="user.avatar_url" :src="user.avatar_url" :alt="user.login" />
          <AvatarFallback class="text-xs">{{ user.login?.charAt(0).toUpperCase() }}</AvatarFallback>
        </Avatar>
        <span class="min-w-0 truncate font-medium">{{ user.login }}</span>
        <Icon name="chevron-up" class="ml-auto size-4 text-muted-foreground" />
      </SidebarMenuButton>
      <Button v-else variant="ghost" size="icon" class="relative rounded-full" :aria-label="$t('user_menu')">
        <Avatar class="h-8 w-8">
          <AvatarImage v-if="user.avatar_url" :src="user.avatar_url" :alt="user.login" />
          <AvatarFallback>{{ user.login?.charAt(0).toUpperCase() }}</AvatarFallback>
        </Avatar>
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent
      :align="variant === 'row' ? 'start' : 'end'"
      :side="variant === 'row' ? 'top' : 'bottom'"
      class="w-56"
    >
      <DropdownMenuLabel>
        <div class="flex flex-col space-y-1">
          <p class="text-sm font-medium leading-none">{{ user.login }}</p>
          <p class="text-xs leading-none text-muted-foreground">{{ user.email }}</p>
        </div>
      </DropdownMenuLabel>
      <template v-if="switchAccounts.length > 1">
        <DropdownMenuSeparator />
        <DropdownMenuLabel class="text-xs font-normal text-muted-foreground">
          {{ $t('account_switch.title') }}
        </DropdownMenuLabel>
        <DropdownMenuItem v-for="account in switchAccounts" :key="account.id" as-child :disabled="account.active">
          <a
            :href="account.active ? undefined : `${address}/switch-account?id=${account.id}`"
            class="flex w-full cursor-pointer items-center"
          >
            <Avatar class="mr-2 h-5 w-5">
              <AvatarImage v-if="account.avatar_url" :src="account.avatar_url" :alt="account.login" />
              <AvatarFallback class="text-xs">{{ account.login?.charAt(0).toUpperCase() }}</AvatarFallback>
            </Avatar>
            <span class="flex-1 truncate">{{ account.login }}</span>
            <Icon v-if="account.active" name="ph:check" class="ml-2 size-4" />
          </a>
        </DropdownMenuItem>
      </template>
      <DropdownMenuSeparator />
      <DropdownMenuItem as-child>
        <router-link :to="{ name: 'login', query: { add: 'true' } }" class="flex w-full cursor-pointer items-center">
          <Icon name="ph:user-plus" class="mr-2 size-4" />
          {{ $t('account_switch.add') }}
        </router-link>
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      <div class="flex items-center gap-1 px-2 py-1.5">
        <Button
          variant="ghost"
          size="icon"
          class="h-8 w-8"
          :class="{ 'bg-accent': storeTheme === 'light' }"
          :title="$t('user.settings.general.theme.light')"
          @click.prevent.stop="storeTheme = 'light'"
        >
          <Icon name="ph:sun" class="size-4" />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          class="h-8 w-8"
          :class="{ 'bg-accent': storeTheme === 'dark' }"
          :title="$t('user.settings.general.theme.dark')"
          @click.prevent.stop="storeTheme = 'dark'"
        >
          <Icon name="ph:moon" class="size-4" />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          class="h-8 w-8"
          :class="{ 'bg-accent': storeTheme === 'auto' }"
          :title="$t('user.settings.general.theme.auto')"
          @click.prevent.stop="storeTheme = 'auto'"
        >
          <Icon name="ph:circle-half" class="size-4" />
        </Button>
      </div>
      <DropdownMenuSeparator />
      <DropdownMenuItem as-child>
        <router-link :to="{ name: 'user' }" class="flex w-full cursor-pointer items-center">
          <Icon name="settings2" class="mr-2 size-4" />
          {{ $t('user.settings.sidebar_title') }}
        </router-link>
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      <DropdownMenuItem as-child>
        <a :href="`${address}/logout`" class="flex w-full cursor-pointer items-center">
          <Icon name="logout" class="mr-2 size-4" />
          {{ switchAccounts.length > 1 ? $t('account_switch.logout_current') : $t('logout') }}
        </a>
      </DropdownMenuItem>
      <DropdownMenuItem v-if="switchAccounts.length > 1" as-child>
        <a :href="`${address}/logout?all=true`" class="flex w-full cursor-pointer items-center">
          <Icon name="logout" class="mr-2 size-4" />
          {{ $t('account_switch.logout_all') }}
        </a>
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>

  <SidebarMenuButton v-else-if="variant === 'row'" as-child size="lg" :tooltip="$t('login')">
    <router-link :to="`/login?url=${route.fullPath}`">
      <Icon name="login" class="size-4" />
      <span class="font-medium">{{ $t('login') }}</span>
    </router-link>
  </SidebarMenuButton>
  <Button v-else as-child variant="default" size="sm">
    <router-link :to="`/login?url=${route.fullPath}`">
      {{ $t('login') }}
    </router-link>
  </Button>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useRoute } from 'vue-router';

import Icon from '~/components/atomic/Icon.vue';
import Avatar from '~/components/ui/avatar/Avatar.vue';
import AvatarFallback from '~/components/ui/avatar/AvatarFallback.vue';
import AvatarImage from '~/components/ui/avatar/AvatarImage.vue';
import { Button } from '~/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import { SidebarMenuButton } from '~/components/ui/sidebar';
import useAuthentication from '~/compositions/useAuthentication';
import useConfig from '~/compositions/useConfig';
import { useTheme } from '~/compositions/useTheme';

withDefaults(defineProps<{ variant?: 'avatar' | 'row' }>(), { variant: 'avatar' });

const route = useRoute();
const { user } = useAuthentication();
const { storeTheme } = useTheme();
const config = useConfig();
const address = `${window.location.protocol}//${window.location.host}${config.rootPath}`;
// Accounts the browser has authenticated with, for quick-switching without a full logout/login.
const switchAccounts = computed(() => config.accounts);
</script>
