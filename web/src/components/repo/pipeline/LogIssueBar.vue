<!--
  Index of the warnings and errors the log classifier found in a step, so a
  problem buried thousands of lines down is one click away rather than
  something you have to scroll for. Renders nothing on a clean run.

  Lays out in the log header: the navigator is one of its items, and the list
  takes a line of its own below them.
-->
<template>
  <div v-if="allIssues.length > 0" data-log-issues class="contents">
    <div
      data-log-issue-nav
      role="group"
      :aria-label="$t('repo.pipeline.issues.navigator')"
      class="order-3 flex w-full min-w-0 items-center gap-1 @2xl/log:order-none @2xl/log:w-auto max-md:w-auto max-md:flex-1 max-md:basis-32 pointer-coarse:-my-px"
    >
      <Button
        variant="ghost"
        size="sm"
        class="h-10 min-w-0 px-2 text-xs md:h-8 pointer-coarse:h-[44px]"
        :aria-expanded="issuesExpanded"
        :title="issueSummary"
        @click="issuesExpanded = !issuesExpanded"
      >
        <Icon v-if="currentGroup?.issue.severity === 'warning'" name="ph:warning" class="text-warning" />
        <Icon v-else-if="currentGroup" name="ph:x-circle" class="text-destructive" />
        <span class="truncate" data-log-issue-position>
          {{
            currentGroup
              ? $t('repo.pipeline.issues.position', { current: currentGroupIndex + 1, total: issueGroups.length })
              : $t('repo.pipeline.issues.all_hidden')
          }}
        </span>
        <span class="sr-only">{{
          issuesExpanded ? $t('repo.pipeline.issues.collapse') : $t('repo.pipeline.issues.expand')
        }}</span>
        <Icon name="chevron-down" class="transition-transform" :class="{ 'rotate-180': issuesExpanded }" />
      </Button>
      <TooltipProvider v-if="issueGroups.length > 0">
        <div class="ml-auto flex shrink-0 items-center gap-1 @2xl/log:ml-0">
          <Tooltip>
            <TooltipTrigger as-child>
              <Button
                variant="ghost"
                size="icon-sm"
                class="size-10 md:size-8 pointer-coarse:size-[44px]"
                data-log-issue-prev
                :disabled="!hasPreviousIssue"
                :aria-label="$t('repo.pipeline.issues.previous')"
                :aria-keyshortcuts="PREVIOUS_ISSUE_KEY"
                @click="goToPreviousIssue"
              >
                <Icon name="ph:arrow-up" />
              </Button>
            </TooltipTrigger>
            <TooltipContent class="flex items-center gap-2">
              {{ $t('repo.pipeline.issues.previous') }}
              <Kbd>{{ PREVIOUS_ISSUE_KEY }}</Kbd>
            </TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger as-child>
              <Button
                variant="ghost"
                size="icon-sm"
                class="size-10 md:size-8 pointer-coarse:size-[44px]"
                data-log-issue-next
                :disabled="!hasNextIssue"
                :aria-label="$t('repo.pipeline.issues.next')"
                :aria-keyshortcuts="NEXT_ISSUE_KEY"
                @click="goToNextIssue"
              >
                <Icon name="ph:arrow-down" />
              </Button>
            </TooltipTrigger>
            <TooltipContent class="flex items-center gap-2">
              {{ $t('repo.pipeline.issues.next') }}
              <Kbd>{{ NEXT_ISSUE_KEY }}</Kbd>
            </TooltipContent>
          </Tooltip>
        </div>
      </TooltipProvider>
    </div>

    <div
      v-if="issuesExpanded && !listHidden"
      class="order-last -mx-2 basis-[calc(100%+1rem)] border-t md:-mx-3 md:-mb-1.5 md:basis-[calc(100%+1.5rem)]"
    >
      <div class="flex flex-wrap items-center gap-2 px-2 py-1.5">
        <TooltipProvider v-if="errorCount > 0">
          <Tooltip>
            <TooltipTrigger as-child>
              <button
                type="button"
                class="flex items-center pointer-coarse:h-[44px]"
                :aria-pressed="!isSeverityMuted('error')"
                @click="toggleSeverity('error')"
              >
                <span
                  class="flex min-h-7 items-center gap-1.5 rounded-md px-2 py-0.5 text-xs whitespace-nowrap transition-colors"
                  :class="
                    isSeverityMuted('error')
                      ? 'text-muted-foreground line-through hover:bg-accent'
                      : 'bg-red-700 font-medium text-white hover:bg-red-800'
                  "
                >
                  <Icon name="ph:x-circle" class="h-3.5 w-3.5" />
                  {{ $t('repo.pipeline.issues.errors', { count: errorCount }) }}
                </span>
              </button>
            </TooltipTrigger>
            <TooltipContent>
              {{
                isSeverityMuted('error')
                  ? $t('repo.pipeline.issues.show_errors')
                  : $t('repo.pipeline.issues.hide_errors')
              }}
            </TooltipContent>
          </Tooltip>
        </TooltipProvider>
        <TooltipProvider v-if="warningCount > 0">
          <Tooltip>
            <TooltipTrigger as-child>
              <button
                type="button"
                class="flex items-center pointer-coarse:h-[44px]"
                :aria-pressed="!isSeverityMuted('warning')"
                @click="toggleSeverity('warning')"
              >
                <span
                  class="flex min-h-7 items-center gap-1.5 rounded-md px-2 py-0.5 text-xs whitespace-nowrap transition-colors"
                  :class="
                    isSeverityMuted('warning')
                      ? 'text-muted-foreground line-through hover:bg-accent'
                      : 'text-foreground hover:bg-accent'
                  "
                >
                  <Icon
                    name="ph:warning"
                    class="h-3.5 w-3.5"
                    :class="{ 'text-warning': !isSeverityMuted('warning') }"
                  />
                  {{ $t('repo.pipeline.issues.warnings', { count: warningCount }) }}
                </span>
              </button>
            </TooltipTrigger>
            <TooltipContent>
              {{
                isSeverityMuted('warning')
                  ? $t('repo.pipeline.issues.show_warnings')
                  : $t('repo.pipeline.issues.hide_warnings')
              }}
            </TooltipContent>
          </Tooltip>
        </TooltipProvider>
      </div>
      <div
        v-if="issueGroups.length > 0"
        data-log-issue-list
        class="max-h-[50vh] min-h-14 resize-y overflow-y-auto border-t"
        :style="{ height: listHeight }"
      >
        <button
          v-for="group in listedGroups"
          :key="group.issue.index"
          type="button"
          data-log-issue-entry
          class="grid w-full grid-cols-[auto_3rem_minmax(0,1fr)] items-baseline gap-x-2 px-2 py-1 text-left text-xs transition-colors hover:bg-accent md:grid-cols-[auto_4rem_minmax(0,1fr)] pointer-coarse:min-h-[44px]!"
          :class="{ 'bg-blue-600/20': isCurrentGroup(group) }"
          @click="selectGroup(group)"
        >
          <span
            class="h-2 w-2 shrink-0 self-center rounded-full"
            :class="group.issue.severity === 'error' ? 'bg-red-600 dark:bg-red-500' : 'bg-yellow-500'"
          />
          <span data-log-issue-number class="font-mono text-right text-muted-foreground">{{ group.issue.number }}</span>
          <span class="flex min-w-0 items-baseline gap-2">
            <span class="min-w-0 flex-1 truncate font-mono text-foreground">{{ group.issue.text }}</span>
            <span
              v-if="group.issue.rootCause"
              data-log-issue-root-cause
              class="shrink-0 rounded-sm bg-destructive px-1 font-medium text-destructive-foreground"
            >
              {{ $t('repo.pipeline.issues.likely_cause') }}
            </span>
            <span
              v-if="group.occurrences.length > 1"
              data-log-issue-count
              class="shrink-0 rounded-full bg-muted px-1.5 font-medium text-foreground"
            >
              {{ $t('repo.pipeline.issues.occurrences', { count: group.occurrences.length }) }}
            </span>
            <span v-if="group.issue.extraLines > 0" class="shrink-0 text-muted-foreground">
              {{ $t('repo.pipeline.issues.more_lines', { count: group.issue.extraLines }) }}
            </span>
            <span
              v-if="group.issue.section"
              class="hidden max-w-[16rem] shrink-0 truncate text-muted-foreground md:block"
            >
              {{ group.issue.section }}
            </span>
          </span>
          <span
            v-if="explanations.has(group.issue.number)"
            data-log-issue-explanation
            class="col-start-3 min-w-0 truncate font-mono text-muted-foreground"
          >
            {{ explanations.get(group.issue.number) }}
          </span>
        </button>
        <p v-if="hasHiddenIssues" class="px-2 py-1.5 text-xs text-muted-foreground">
          {{ $t('repo.pipeline.issues.truncated', { shown: listedGroups.length, total: issueGroups.length }) }}
        </p>
      </div>
    </div>
  </div>
</template>

<script lang="ts" setup>
import Icon from '~/components/atomic/Icon.vue';
import { Button } from '~/components/ui/button';
import { Kbd } from '~/components/ui/kbd';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip';
import { useActionFeedback } from '~/compositions/useActionFeedback';
import type { IssueLogLine, LogIssue, LogIssueSeverity } from '~/lib/log-issues';
import { buildIssueIndex, NEXT_ISSUE_KEY, PREVIOUS_ISSUE_KEY } from '~/lib/log-issues';
import { failureExplanation } from './log-severity';
import { useMediaQuery, useStorage } from '@vueuse/core';
import { unescape } from 'lodash';
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

interface IssueGroup {
  issue: LogIssue;
  occurrences: LogIssue[];
}

const props = defineProps<{
  lines: readonly IssueLogLine[];
  /** The line the log has selected, which the position follows. */
  activeLine?: number | null;
  /** Gives the log the room back while something else is using it, such as a search. */
  listHidden?: boolean;
}>();
const emit = defineEmits<{ (event: 'jump', lineNumber: number): true }>();

const i18n = useI18n();
const isCoarsePointer = useMediaQuery('(pointer: coarse)');

const ISSUE_LIST_LIMIT = 200;
const ISSUE_LIST_DEFAULT_ROWS = 6;
const ISSUE_ROW_REM = 1.625;
const ISSUE_TOUCH_ROW_REM = 44 / 14;
const ISSUE_EXPLANATION_REM = 1.25;
const EXPLANATION_LOOKAHEAD = 8;
const HTML_TAG_REGEX = /<[^>]*>/g;
const issuesExpanded = ref(false);
const { isActive: isIssuesCopied, copy } = useActionFeedback();
const issuesCopied = computed(() => isIssuesCopied());
// Kept as an array rather than a Set so it survives a round trip through
// localStorage, and remembered per browser like the other log-view settings.
const mutedSeverities = useStorage<LogIssueSeverity[]>('crow:log-issue-severities', []);
const currentGroupIndex = ref(0);
// The occurrence last jumped to, which decides where picking its row again goes.
const currentLine = ref<number | null>(null);

/** A message repeated through the log is one issue, in the order of its first occurrence. */
function groupIssues(list: readonly LogIssue[]): IssueGroup[] {
  const groups = new Map<string, IssueGroup>();
  for (const issue of list) {
    const key = `${issue.severity}:${issue.text}`;
    const group = groups.get(key);
    if (group) {
      group.occurrences.push(issue);
    } else {
      groups.set(key, { issue, occurrences: [issue] });
    }
  }
  return [...groups.values()].toSorted((a, b) => Number(!!b.issue.rootCause) - Number(!!a.issue.rootCause));
}

const allIssues = computed(() => buildIssueIndex(props.lines));
const allGroups = computed(() => groupIssues(allIssues.value));
const warningCount = computed(() => allGroups.value.filter((group) => group.issue.severity === 'warning').length);
const errorCount = computed(() => allGroups.value.length - warningCount.value);
/** The issues the severity chips currently leave visible, in log order. */
const issues = computed(() => allIssues.value.filter((issue) => !isSeverityMuted(issue.severity)));
const issueGroups = computed(() => groupIssues(issues.value));
const currentGroup = computed(() => issueGroups.value.at(currentGroupIndex.value));
const issueSummary = computed(() =>
  [
    errorCount.value > 0 ? i18n.t('repo.pipeline.issues.errors', { count: errorCount.value }) : '',
    warningCount.value > 0 ? i18n.t('repo.pipeline.issues.warnings', { count: warningCount.value }) : '',
  ]
    .filter(Boolean)
    .join(', '),
);
const listedGroups = computed(() => issueGroups.value.slice(0, ISSUE_LIST_LIMIT));
/** The lines saying why the listed tests failed, by the number of their failure line. */
const explanations = computed(() => {
  const rootCause = allIssues.value.find((issue) => issue.rootCause)?.text;
  const listed = new Map(listedGroups.value.map((group) => [group.issue.number, group.issue.text]));
  const found = new Map<number, string>();
  for (const [index, line] of props.lines.entries()) {
    const text = listed.get(line.number);
    if (text !== undefined) {
      const following = props.lines
        .slice(index + 1, index + 1 + EXPLANATION_LOOKAHEAD)
        .map((next) => unescape((next.text ?? '').replace(HTML_TAG_REGEX, '')));
      const explanation = failureExplanation(text, following);
      if (explanation && explanation !== rootCause) {
        found.set(line.number, explanation);
      }
    }
  }
  return found;
});
const hasHiddenIssues = computed(() => issueGroups.value.length > listedGroups.value.length);
const listHeight = computed(() => {
  const rows = Math.min(listedGroups.value.length, ISSUE_LIST_DEFAULT_ROWS);
  const rowHeight = isCoarsePointer.value ? ISSUE_TOUCH_ROW_REM : ISSUE_ROW_REM;
  return `${rows * rowHeight + Math.min(explanations.value.size, rows) * ISSUE_EXPLANATION_REM + 0.5}rem`;
});

const hasPreviousIssue = computed(() => currentGroupIndex.value > 0);
const hasNextIssue = computed(() => currentGroupIndex.value < issueGroups.value.length - 1);

function isSeverityMuted(severity: LogIssueSeverity): boolean {
  return mutedSeverities.value.includes(severity);
}

function toggleSeverity(severity: LogIssueSeverity) {
  const next = isSeverityMuted(severity)
    ? mutedSeverities.value.filter((muted) => muted !== severity)
    : [...mutedSeverities.value, severity];
  mutedSeverities.value = next;
  currentGroupIndex.value = 0;
  currentLine.value = null;
}

function jumpTo(index: number, lineNumber: number) {
  currentGroupIndex.value = index;
  currentLine.value = lineNumber;
  emit('jump', lineNumber);
}

function goToIssue(index: number) {
  const count = issueGroups.value.length;
  if (count === 0) return;
  const wrapped = ((index % count) + count) % count;
  jumpTo(wrapped, issueGroups.value[wrapped].issue.number);
}

function goToNextIssue() {
  goToIssue(currentGroupIndex.value + 1);
}

function goToPreviousIssue() {
  goToIssue(currentGroupIndex.value - 1);
}

/** Picking a repeated message again moves on to its next occurrence. */
function selectGroup(group: IssueGroup) {
  const line = currentLine.value ?? currentGroup.value?.issue.number;
  const position = group.occurrences.findIndex((occurrence) => occurrence.number === line);
  const target = group.occurrences[(position + 1) % group.occurrences.length];
  jumpTo(issueGroups.value.indexOf(group), target.number);
}

function isCurrentGroup(group: IssueGroup): boolean {
  return group === currentGroup.value;
}

async function copyIssues() {
  const text = issues.value.map((issue) => `${issue.number}\t${issue.severity}\t${issue.text}`).join('\n');
  await copy(text);
}

const canCopyIssues = computed(() => issues.value.length > 0);
const hasIssues = computed(() => allIssues.value.length > 0);

defineExpose({ goToNextIssue, goToPreviousIssue, copyIssues, canCopyIssues, hasIssues, issuesCopied });

// A step that streams new lines can shrink or grow the index under the cursor.
watch(issueGroups, (groups) => {
  if (currentGroupIndex.value >= groups.length) {
    currentGroupIndex.value = 0;
  }
});

watch(
  [() => props.activeLine, issueGroups],
  ([line, groups]) => {
    const index = groups.findIndex((group) => group.occurrences.some((issue) => issue.number === line));
    if (index !== -1) {
      currentGroupIndex.value = index;
      currentLine.value = line ?? null;
    }
  },
  { immediate: true },
);

onBeforeUnmount(() => {});
</script>
