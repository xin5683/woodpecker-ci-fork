import { WebhookEvents } from '~/lib/api/types';

// The readable name of a webhook event, or the event itself for one the UI does not know.
export function webhookEventLabel(event: string, t: (key: string) => string): string {
  switch (event) {
    case WebhookEvents.Push:
      return t('repo.pipeline.event.push');
    case WebhookEvents.Tag:
      return t('repo.pipeline.event.tag');
    case WebhookEvents.Release:
      return t('repo.pipeline.event.release');
    case WebhookEvents.PullRequest:
      return t('repo.pipeline.event.pr');
    case WebhookEvents.PullRequestClosed:
      return t('repo.pipeline.event.pr_closed');
    case WebhookEvents.PullRequestMerged:
      return t('repo.pipeline.event.pr_merged');
    case WebhookEvents.PullRequestEdited:
      return t('repo.pipeline.event.pr_edited');
    case WebhookEvents.Deploy:
      return t('repo.pipeline.event.deploy');
    case WebhookEvents.Cron:
      return t('repo.pipeline.event.cron');
    case WebhookEvents.Manual:
      return t('repo.pipeline.event.manual');
    default:
      return event;
  }
}
