import { useDate } from '~/compositions/useDate';
import type { GraphCell, GraphNeed } from '~/lib/pipeline-graph-model';
import type { GraphState } from '~/lib/pipeline-graph-state';
import type { SkipReason } from '~/lib/step-skip-reason';
import { useI18n } from 'vue-i18n';

/** The words describing a step of the graph, shared by its card and list renderings. */
export function useGraphStepText() {
  const { t } = useI18n();
  const { prettyDuration } = useDate();

  function skipReasonLabel(reason: SkipReason | undefined): string {
    switch (reason?.kind) {
      case 'dependency_failed':
        return t('repo.pipeline.skip_reason.dependency_failed', { step: reason.dependency });
      case 'cancelled':
        return t('repo.pipeline.skip_reason.cancelled');
      case 'workflow_skipped':
        return t('repo.pipeline.skip_reason.workflow_skipped');
      case 'workflow_declined':
        return t('repo.pipeline.skip_reason.workflow_declined');
      case 'workflow_stopped':
        return t('repo.pipeline.skip_reason.workflow_stopped');
      case 'workflow_error':
        return t('repo.pipeline.skip_reason.workflow_error', { error: reason.message });
      case 'only_on_failure':
        return t('repo.pipeline.skip_reason.only_on_failure');
      case undefined:
        return '';
    }
  }

  /** The workflow a step's whole workflow was skipped for, by what became of the ones it needs. */
  function blockingNeeds(cell: GraphCell, needs: readonly GraphNeed[]): { state: GraphState; names: string } | null {
    if (cell.skipReason?.kind !== 'workflow_skipped') return null;
    for (const state of ['failed', 'skipped'] as const) {
      const names = needs.filter((need) => need.state === state).map((need) => need.name);
      if (names.length > 0) return { state, names: names.join(', ') };
    }
    return null;
  }

  function skipReasonText(cell: GraphCell, needs: readonly GraphNeed[] = []): string {
    const blocking = blockingNeeds(cell, needs);
    if (blocking?.state === 'failed') {
      return t('repo.pipeline.skip_reason.dependency_failed', { step: blocking.names });
    }
    if (blocking?.state === 'skipped') {
      return t('repo.pipeline.skip_reason.dependency_skipped', { step: blocking.names });
    }
    return skipReasonLabel(cell.skipReason);
  }

  /** The same reason as a sentence about several steps, for a note below the graph. */
  function skipNoteText(cell: GraphCell, stepNames: readonly string[], needs: readonly GraphNeed[] = []): string {
    const steps = stepNames.join(', ');
    const blocking = blockingNeeds(cell, needs);
    if (blocking?.state === 'failed') {
      return t('repo.pipeline.skip_note.dependency_failed', { steps, step: blocking.names });
    }
    if (blocking?.state === 'skipped') {
      return t('repo.pipeline.skip_note.dependency_skipped', { steps, step: blocking.names });
    }
    const reason = cell.skipReason;
    switch (reason?.kind) {
      case 'dependency_failed':
        return t('repo.pipeline.skip_note.dependency_failed', { steps, step: reason.dependency });
      case 'cancelled':
        return t('repo.pipeline.skip_note.cancelled', { steps });
      case 'workflow_skipped':
        return t('repo.pipeline.skip_note.workflow_skipped', { steps });
      case 'workflow_declined':
        return t('repo.pipeline.skip_note.workflow_declined', { steps });
      case 'workflow_stopped':
        return t('repo.pipeline.skip_note.workflow_stopped', { steps });
      case 'workflow_error':
        return t('repo.pipeline.skip_note.workflow_error', { steps, error: reason.message });
      case 'only_on_failure':
        return t('repo.pipeline.skip_note.only_on_failure', { steps });
      case undefined:
        return '';
    }
  }

  /** The elapsed time or waiting state of a step; `now` is in unix seconds. */
  function progressText(cell: GraphCell, now: number): string {
    const { state } = cell;
    const started = cell.step.started ?? 0;
    const finished = cell.step.finished ?? 0;
    if (state === 'running' && started > 0) {
      return prettyDuration((now - started) * 1000);
    }
    if (started > 0 && finished > 0) {
      return prettyDuration((finished - started) * 1000);
    }
    if (state === 'pending' && !cell.awaitingApproval) {
      return t('repo.pipeline.graph.queued');
    }
    if (state === 'pending' || state === 'waiting') {
      return t('repo.pipeline.graph.awaiting_approval');
    }
    return '';
  }

  return { skipReasonLabel, skipReasonText, skipNoteText, progressText };
}
