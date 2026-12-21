<template>
  <Dialog :open="secret !== null" @update:open="(open) => !open && $emit('close')">
    <DialogContent class="sm:max-w-[600px] max-h-[90vh] overflow-y-auto">
      <DialogHeader>
        <DialogTitle class="break-all">{{ secret?.name }}</DialogTitle>
        <DialogDescription>
          <Badge variant="secondary">{{ $t('readonly') }}</Badge>
        </DialogDescription>
      </DialogHeader>

      <dl class="space-y-4 text-sm">
        <div class="space-y-1">
          <dt class="font-medium">{{ $t('secrets.plugins.images') }}</dt>
          <dd v-if="secret?.images?.length" class="flex flex-col gap-1">
            <code v-for="image in secret.images" :key="image" class="break-all">{{ image }}</code>
          </dd>
          <dd v-else class="text-muted-foreground">{{ $t('secrets.plugins.desc') }}</dd>
        </div>

        <div class="space-y-1">
          <dt class="font-medium">{{ $t('secrets.events.events') }}</dt>
          <dd class="flex flex-wrap gap-1">
            <Badge v-for="event in secret?.events" :key="event" variant="outline" class="text-xs">{{
              webhookEventLabel(event, t)
            }}</Badge>
          </dd>
        </div>
      </dl>

      <DialogFooter>
        <Button type="button" variant="outline" @click="$emit('close')">{{ $t('close') }}</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { useI18n } from 'vue-i18n';

import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '~/components/ui/dialog';
import type { SecretWithOrg } from '~/lib/api/types';
import { webhookEventLabel } from '~/lib/event-label';

defineProps<{ secret: SecretWithOrg | null }>();
defineEmits<{ (event: 'close'): void }>();

const { t } = useI18n();
</script>
