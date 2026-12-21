<template>
  <HoverCard :open-delay="200" @update:open="handleOpenChange">
    <HoverCardTrigger as-child>
      <Avatar :class="sizeClass" :aria-label="username" class="cursor-pointer rounded-md">
        <AvatarImage v-if="avatarUrl" :src="avatarUrl" :alt="username" />
        <AvatarFallback class="rounded-md text-xs">{{ initials }}</AvatarFallback>
      </Avatar>
    </HoverCardTrigger>
    <HoverCardContent class="w-80" side="top">
      <div v-if="isLoading" class="flex items-center justify-center py-4">
        <Icon name="loading" class="h-5 w-5 animate-spin" />
      </div>
      <div v-else class="flex gap-4 relative">
        <Avatar class="h-12 w-12 rounded-md" :aria-label="username">
          <AvatarImage v-if="avatarUrl" :src="avatarUrl" :alt="username" />
          <AvatarFallback class="rounded-md">{{ initials }}</AvatarFallback>
        </Avatar>
        <div class="space-y-2 flex-1">
          <div class="flex items-center gap-2">
            <a
              v-if="forgeProfileUrl"
              :href="forgeProfileUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="text-sm font-semibold hover:underline"
            >
              {{ username }}
            </a>
            <h4 v-else class="text-sm font-semibold">{{ username }}</h4>
            <Badge v-if="userData?.admin" variant="default" class="text-xs">
              {{ $t('admin.settings.users.admin.admin') }}
            </Badge>
          </div>
          <p v-if="userData?.description" class="text-sm text-muted-foreground">
            {{ userData.description }}
          </p>
          <div v-if="userData?.timezone" class="flex items-center gap-1">
            <Icon name="ph:clock" class="h-3 w-3 opacity-70" />
            <span class="text-xs text-muted-foreground">{{ userData.timezone }}</span>
          </div>
          <div v-if="orgs && orgs.length > 0" class="flex flex-wrap gap-1 pt-1">
            <Badge v-for="org in orgs" :key="org.id" variant="secondary" class="text-xs">
              {{ org.name }}
            </Badge>
          </div>
        </div>
        <Icon v-if="forgeData" :name="getForgeIconName(forgeData)" class="absolute top-0 right-0 h-4 w-4 opacity-70" />
      </div>
    </HoverCardContent>
  </HoverCard>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';

import Icon from '~/components/atomic/Icon.vue';
import { Avatar, AvatarImage, AvatarFallback } from '~/components/ui/avatar';
import { Badge } from '~/components/ui/badge';
import { HoverCard, HoverCardContent, HoverCardTrigger } from '~/components/ui/hover-card';
import useApiClient from '~/compositions/useApiClient';
import type { User, Forge } from '~/lib/api/types';
import type { IconNames } from '~/components/atomic/Icon.types';

const props = withDefaults(
  defineProps<{
    avatarUrl: string;
    username: string;
    description?: string;
    timezone?: string;
    orgs?: Org[];
    size?: 'sm' | 'md' | 'lg';
    forgeId?: number; // Optional: use this forge instead of user's primary forge
  }>(),
  {
    size: 'md',
  },
);

const NAME_SEPARATOR = /[\s._-]+/;
const initials = computed(() => {
  const parts = props.username.split(NAME_SEPARATOR).filter(Boolean);
  return (
    (parts.length > 1
      ? parts
          .map((part) => part[0])
          .slice(0, 2)
          .join('')
      : parts[0]?.slice(0, 2)
    )?.toUpperCase() || '?'
  );
});

const TRAILING_SLASH_REGEX = /\/$/;

interface Org {
  id: number;
  name: string;
}

const apiClient = useApiClient();
const userData = ref<User | null>(null);
const forgeData = ref<Forge | null>(null);
const isLoading = ref(false);
const hasFetched = ref(false);

// Compute forge profile URL
const forgeProfileUrl = computed(() => {
  if (!forgeData.value || !props.username) return null;

  const forgeUrl = forgeData.value.url.replace(TRAILING_SLASH_REGEX, ''); // Remove trailing slash
  return `${forgeUrl}/${props.username}`;
});

async function handleOpenChange(open: boolean) {
  if (open && !hasFetched.value) {
    isLoading.value = true;
    try {
      // Authors may not be registered Crow users (e.g. forge bots), so a 404 is
      // expected here — fetch silently and let the catch below handle it.
      userData.value = await apiClient.getUser(props.username, { silent: true });

      // Determine which forge to use: prefer explicit forgeId prop, fall back to user's primary forge
      const forgeIdToUse = props.forgeId ?? userData.value?.forge_id;

      // Fetch forge data
      if (forgeIdToUse) {
        try {
          forgeData.value = await apiClient.getForge(forgeIdToUse, { silent: true });
        } catch (error) {
          console.error('Failed to fetch forge data:', error);
        }
      }

      hasFetched.value = true;
    } catch (error) {
      console.error('Failed to fetch user data:', error);
    } finally {
      isLoading.value = false;
    }
  }
}

// Map forge types to local icon names, with special handling for known instances
function getForgeIconName(forge: Forge): IconNames {
  // Check for specific forge instances by URL
  if (forge.url.toLowerCase().includes('codeberg')) {
    return 'codeberg';
  }
  if (forge.url.toLowerCase().includes('codefloe')) {
    return 'codefloe';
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
  return typeToIcon[forge.type] || 'repo';
}

const sizeClass = computed(() => {
  switch (props.size) {
    case 'sm':
      return 'w-5 h-5';
    case 'md':
      return 'w-6 h-6';
    case 'lg':
      return 'w-8 h-8';
    default:
      return 'w-6 h-6';
  }
});
</script>
