<template>
  <Dialog v-model:open="isOpen">
    <DialogContent class="max-w-lg">
      <DialogHeader>
        <DialogTitle>{{ $t('keyboard_shortcuts.title') }}</DialogTitle>
        <DialogDescription>{{ $t('keyboard_shortcuts.description') }}</DialogDescription>
      </DialogHeader>

      <div class="space-y-4 max-h-[60vh] overflow-y-auto pr-1">
        <div v-for="group in shortcutGroups" :key="group.label">
          <h3 class="text-sm font-medium text-muted-foreground mb-2">{{ group.label }}</h3>
          <div class="space-y-1">
            <div
              v-for="shortcut in group.shortcuts"
              :key="shortcut.label"
              class="flex items-center justify-between py-1.5 px-2 rounded-md hover:bg-muted/50"
            >
              <span class="text-sm text-foreground">{{ shortcut.label }}</span>
              <KbdGroup>
                <Kbd v-for="(key, i) in shortcut.keys" :key="i">{{ key }}</Kbd>
              </KbdGroup>
            </div>
          </div>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '~/components/ui/dialog';
import { Kbd } from '~/components/ui/kbd';
import KbdGroup from '~/components/ui/kbd/KbdGroup.vue';
import { useKeyboardShortcutsDialog } from '~/compositions/useKeyboardShortcutsDialog';
import {
  COPY_LINE_LINK_KEY,
  NEXT_ISSUE_KEY,
  NEXT_LINE_KEY,
  PREVIOUS_ISSUE_KEY,
  PREVIOUS_LINE_KEY,
} from '~/lib/log-issues';

const { t } = useI18n();
const { isOpen } = useKeyboardShortcutsDialog();

const isMac = navigator.userAgent.includes('Mac');
const metaKey = isMac ? '⌘' : 'Ctrl';

const shortcutGroups = computed(() => [
  {
    label: t('keyboard_shortcuts.pipeline_log'),
    shortcuts: [
      { label: t('repo.pipeline.issues.next'), keys: [NEXT_ISSUE_KEY] },
      { label: t('repo.pipeline.issues.previous'), keys: [PREVIOUS_ISSUE_KEY] },
      { label: t('keyboard_shortcuts.search_log'), keys: [metaKey, 'F'] },
      { label: t('keyboard_shortcuts.next_log_line'), keys: [NEXT_LINE_KEY.toUpperCase()] },
      { label: t('keyboard_shortcuts.previous_log_line'), keys: [PREVIOUS_LINE_KEY.toUpperCase()] },
      { label: t('keyboard_shortcuts.copy_line_link'), keys: [COPY_LINE_LINK_KEY.toUpperCase()] },
    ],
  },
  {
    label: t('keyboard_shortcuts.lists'),
    shortcuts: [
      { label: t('keyboard_shortcuts.next_row'), keys: ['J'] },
      { label: t('keyboard_shortcuts.previous_row'), keys: ['K'] },
      { label: t('keyboard_shortcuts.first_row'), keys: ['Home'] },
      { label: t('keyboard_shortcuts.last_row'), keys: ['End'] },
      { label: t('keyboard_shortcuts.open_row'), keys: ['Enter'] },
      { label: t('keyboard_shortcuts.row_actions'), keys: ['←', '→'] },
      { label: t('keyboard_shortcuts.leave_row_actions'), keys: ['Esc'] },
    ],
  },
  {
    label: t('keyboard_shortcuts.general'),
    shortcuts: [
      { label: t('command_palette.title'), keys: [metaKey, 'K'] },
      { label: t('keyboard_shortcuts.show_shortcuts'), keys: ['?'] },
    ],
  },
  {
    label: t('keyboard_shortcuts.navigation'),
    shortcuts: [
      { label: t('repositories.title'), keys: ['Alt', 'R'] },
      { label: t('admin.settings.agents.agents'), keys: ['Alt', 'A'] },
      { label: t('admin.settings.autoscalers.autoscalers'), keys: ['Alt', 'U'] },
      { label: t('secrets.secrets'), keys: ['Alt', 'S'] },
      { label: t('registries.registries'), keys: ['Alt', 'Shift', 'R'] },
      { label: t('access_tokens.title'), keys: ['Alt', 'T'] },
      { label: t('repo.settings.crons.crons'), keys: ['Alt', 'C'] },
      { label: t('metrics.title'), keys: ['Alt', 'M'] },
      { label: t('integrations.title'), keys: ['Alt', 'I'] },
    ],
  },
]);
</script>
