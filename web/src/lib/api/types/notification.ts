export type NotificationEvent = 'success' | 'failure' | 'status_change';

export interface SMTPStatus {
  configured: boolean;
  host?: string;
  port?: number;
  from?: string;
  auth_type?: string;
}

export interface SMTPTestResult {
  success: boolean;
  message: string;
}

export type NotifyWebhookFormat = 'crow' | 'discord' | 'slack' | 'ntfy' | 'gotify';

/** A webhook that posts pipeline outcomes of a repository, or of every repository of an organization. */
export interface NotifyWebhook {
  id: number;
  org_id: number;
  repo_id: number;
  name: string;
  /** Host of the URL; the URL itself is never returned. */
  host: string;
  has_secret: boolean;
  format: NotifyWebhookFormat;
  events: NotificationEvent[];
  /** Empty for every event except pull requests. */
  trigger_events: string[];
  /** Empty for any branch, cron name or environment. */
  target: string;
  enabled: boolean;
  last_delivery: number;
  last_status: number;
  last_error: string;
  created: number;
  updated: number;
}

export interface NotifyWebhookInput {
  name: string;
  url: string;
  secret?: string;
  format: NotifyWebhookFormat;
  events: NotificationEvent[];
  trigger_events: string[];
  target: string;
  enabled: boolean;
}

/** Fields to change; url and secret are only sent when they are replaced. */
export type NotifyWebhookPatch = Partial<NotifyWebhookInput>;

export interface NotifyWebhookTestResult {
  status: number;
  error?: string;
}

/** Owner of notification webhooks. */
export interface NotifyWebhookScope {
  type: 'repo' | 'org';
  id: number;
}
