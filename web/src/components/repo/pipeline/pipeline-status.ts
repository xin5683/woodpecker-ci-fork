import { computed } from 'vue';
import type { Ref } from 'vue';
import { useNow, useIntervalFn } from '@vueuse/core';
import { useI18n } from 'vue-i18n';
import type { Pipeline, PipelineStatus } from '~/lib/api/types';

/** Semantic roles are independent of a theme's brand/action colour. */
export const pipelineStatusClasses: Record<PipelineStatus, string> = {
  failure: 'text-status-failure',
  error: 'text-status-failure',
  success: 'text-status-success',
  running: 'text-status-running',
  started: 'text-status-running',
  preparing: 'text-status-running',
  pending: 'text-muted-foreground',
  blocked: 'text-status-warning',
  declined: 'text-muted-foreground',
  killed: 'text-muted-foreground',
  skipped: 'text-muted-foreground',
};

const ATTENTION_STATUSES: PipelineStatus[] = ['failure', 'error', 'blocked', 'running', 'started', 'preparing'];

/** The states someone has to act on or watch. Lists keep colour and weight for these alone. */
export function needsAttention(status: PipelineStatus): boolean {
  return ATTENTION_STATUSES.includes(status);
}

const STATUS_WORD_STATUSES: PipelineStatus[] = ['running', 'started', 'preparing', 'pending', 'blocked'];

/** Rows spell out a state only while a run is in flight or waiting on someone; the icon says the rest. */
export function showsStatusWord(status: PipelineStatus): boolean {
  return STATUS_WORD_STATUSES.includes(status);
}

export function compactPipelineDuration(seconds: number): string {
  const total = Math.max(0, Math.floor(seconds));
  if (total >= 86400) return `${Math.floor(total / 86400)}d ${Math.floor((total % 86400) / 3600)}h`;
  if (total >= 3600) return `${Math.floor(total / 3600)}h ${Math.floor((total % 3600) / 60)}m`;
  if (total >= 60) return `${Math.floor(total / 60)}m ${total % 60}s`;
  return `${total}s`;
}

export function useListPipeline(pipeline: Ref<Pipeline | undefined>) {
  // eslint-disable-next-line promise/prefer-await-to-callbacks -- VueUse scheduler requires a callback.
  const now = useNow({ scheduler: (callback) => useIntervalFn(callback, 1000) });
  const { locale, t } = useI18n();
  const relativeAge = computed(() => {
    if (pipeline.value?.created === undefined || pipeline.value.created === 0) return t('time.not_started');
    const seconds = Math.round((pipeline.value.created * 1000 - now.value.getTime()) / 1000);
    const formatter = new Intl.RelativeTimeFormat(locale.value, { numeric: 'auto', style: 'narrow' });
    for (const [unit, size] of [
      ['year', 31536000],
      ['month', 2592000],
      ['day', 86400],
      ['hour', 3600],
      ['minute', 60],
    ] as const) {
      if (Math.abs(seconds) >= size) return formatter.format(Math.round(seconds / size), unit);
    }
    return formatter.format(seconds, 'second');
  });
  const compactDuration = computed(() => {
    const run = pipeline.value;
    if (run?.started === undefined || run.started === 0) return '—';
    const end = ['running', 'started'].includes(run.status) ? now.value.getTime() / 1000 : run.finished || run.updated;
    return compactPipelineDuration(end - run.started);
  });
  return { relativeAge, compactDuration };
}

export function usePipelineStatusLabels() {
  const { t } = useI18n();
  return computed(() => ({
    blocked: t('repo.pipeline.status.blocked'),
    declined: t('repo.pipeline.status.declined'),
    error: t('repo.pipeline.status.error'),
    failure: t('repo.pipeline.status.failure'),
    killed: t('repo.pipeline.status.killed'),
    pending: t('repo.pipeline.status.pending'),
    preparing: t('repo.pipeline.status.preparing'),
    running: t('repo.pipeline.status.running'),
    skipped: t('repo.pipeline.status.skipped'),
    started: t('repo.pipeline.status.started'),
    success: t('repo.pipeline.status.success'),
  }));
}

/** A badge's border, fill and text for a state; quiet states share the neutral look. */
export function pipelineStatusBadgeClass(status: PipelineStatus): string {
  if (status === 'failure' || status === 'error')
    return 'border-status-failure/40 bg-status-failure/10 text-status-failure';
  if (status === 'success') return 'border-status-success/40 bg-status-success/10 text-status-success';
  if (status === 'blocked') return 'border-status-warning/40 bg-status-warning/10 text-status-warning';
  if (['running', 'started', 'preparing'].includes(status))
    return 'border-status-running/40 bg-status-running/10 text-status-running';
  return 'border-border bg-muted text-muted-foreground';
}

/** Names what started a run; anything unknown reads as a push. */
export function usePipelineEventLabel() {
  const { t } = useI18n();
  return (event: string | undefined): string => {
    switch (event ?? '') {
      case 'pull_request':
        return t('repo.pipeline.event.pr');
      case 'pull_request_closed':
        return t('repo.pipeline.event.pr_closed');
      case 'pull_request_merged':
        return t('repo.pipeline.event.pr_merged');
      case 'pull_request_edited':
        return t('repo.pipeline.event.pr_edited');
      case 'deployment':
        return t('repo.pipeline.event.deploy');
      case 'tag':
        return t('repo.pipeline.event.tag');
      case 'release':
        return t('repo.pipeline.event.release');
      case 'cron':
        return t('repo.pipeline.event.cron');
      case 'manual':
        return t('repo.pipeline.event.manual');
      default:
        return t('repo.pipeline.event.push');
    }
  };
}

export function pipelineSearchTerms(status: PipelineStatus): string {
  if (status === 'failure' || status === 'error') return `${status} failed failing broken`;
  if (status === 'success') return `${status} passed passing`;
  if (status === 'blocked') return `${status} approval awaiting`;
  if (status === 'killed') return `${status} cancelled canceled stopped`;
  return status;
}

export function normalizePipelineRef(value: string | undefined): string {
  return (value ?? '').replaceAll('refs/tags/', '').replaceAll('refs/heads/', '');
}
