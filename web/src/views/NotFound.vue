<template>
  <div class="flex h-full w-full flex-1 flex-col items-center justify-center gap-6 p-4">
    <img :src="logoSrc" alt="" class="h-16 w-16 opacity-40" />
    <div class="max-w-prose text-center">
      <p class="text-4xl font-bold text-foreground" aria-hidden="true">{{ $t('not_found.heading') }}</p>
      <h1 class="mt-2 text-xl font-semibold text-foreground">{{ title ?? $t('not_found.not_found') }}</h1>
      <p class="mt-2 text-muted-foreground">{{ description ?? $t('not_found.description') }}</p>
    </div>
    <Button as-child>
      <router-link replace :to="backTo ?? { name: 'home' }">
        {{ backLabel ?? $t('not_found.back_home') }}
      </router-link>
    </Button>
  </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import type { RouteLocationRaw } from 'vue-router';

import LogoLight from '~/assets/logo-dark.png';
import LogoDark from '~/assets/logo.png';
import { Button } from '~/components/ui/button';
import { useCrowTitle } from '~/compositions/useCrowTitle';
import { useTheme } from '~/compositions/useTheme';

const props = defineProps<{
  title?: string;
  description?: string;
  backTo?: RouteLocationRaw;
  backLabel?: string;
}>();

const { theme } = useTheme();
const { t } = useI18n();

const logoSrc = computed(() => (theme.value === 'dark' ? LogoLight : LogoDark));

useCrowTitle(computed(() => [props.title ?? t('not_found.not_found')]));
</script>
