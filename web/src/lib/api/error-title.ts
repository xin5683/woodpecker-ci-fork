import { ApiRequestError } from '~/lib/api/client';

type Translate = (key: string, params?: Record<string, unknown>) => string;

// The toast title for a failed API request, so the title says what kind of failure it
// was and the text only has to carry the server's detail.
export function apiErrorTitle(status: number | undefined, t: (key: string) => string): string {
  if (status === 400 || status === 422) return t('errors.invalid_request');
  if (status === 403) return t('errors.forbidden');
  if (status === 409) return t('errors.conflict');
  if (status === 429) return t('errors.rate_limited');
  if (status !== undefined && status >= 500) return t('errors.server_error');
  return t('notify_title_error');
}

const BRACKETED_PREFIX_REGEX = /^\[[\w\s]+\]\s*/;
const ENDPOINT_MARKER = 'Endpoint:';

// The server's text can arrive as JSON behind a prefix.
export function parseErrorMessage(message: string): string {
  const jsonStart = message.indexOf('{');
  if (jsonStart === -1) return message;
  try {
    const parsed = JSON.parse(message.slice(jsonStart)) as { error?: string } | null;
    return parsed?.error ?? message;
  } catch {
    return message;
  }
}

// Strips what is meant for logs, like a [compiler] or [linter] prefix and an "Endpoint:" suffix.
export function cleanErrorMessage(message: string): string {
  const text = parseErrorMessage(message.trim()).replace(BRACKETED_PREFIX_REGEX, '');
  const markerIndex = text.indexOf(ENDPOINT_MARKER);
  return markerIndex === -1 ? text : text.slice(0, markerIndex).trim();
}

// What a form shows for a failed save. A silent request skips the toast handler, so it
// gets the same wording here.
export function apiErrorMessage(error: unknown, t: (key: string) => string): string {
  if (error instanceof TypeError) return t('errors.network');
  const message = (error as { message?: string } | undefined)?.message ?? String(error);
  return cleanErrorMessage(message) || t('unknown_error');
}

type WriteTitle = (t: Translate, params?: Record<string, unknown>) => string;

const API_PREFIX_REGEX = /^\/api\/(?:v\d+\/)?/;
const QUERY_REGEX = /\?.*$/;

// A write that is an action of its own, tested in order against "METHOD path".
const WRITE_ACTIONS: [RegExp, WriteTitle][] = [
  [/^POST repos$/, (t, params) => t('errors.write.enable_repo', params)],
  [/^POST repos\/repair$/, (t, params) => t('errors.write.repair_repos', params)],
  [/^PATCH repos\/\d+$/, (t, params) => t('errors.write.save_repo_settings', params)],
  [/^DELETE repos\/\d+$/, (t, params) => t('errors.write.delete_repo', params)],
  [/^POST repos\/\d+\/repair$/, (t, params) => t('errors.write.repair_repo', params)],
  [/^POST repos\/\d+\/rotate-webhook-secret$/, (t, params) => t('errors.write.rotate_webhook_secret', params)],
  [/^POST repos\/\d+\/import-settings$/, (t, params) => t('errors.write.import_settings', params)],
  [/^POST repos\/\d+\/pipelines$/, (t, params) => t('errors.write.run_pipeline', params)],
  [/^POST repos\/\d+\/pipelines\/(?<number>\d+)\/cancel$/, (t, params) => t('errors.write.cancel_pipeline', params)],
  [
    /^POST repos\/\d+\/pipelines\/(?<number>\d+)\/approve(?:-always)?$/,
    (t, params) => t('errors.write.approve_pipeline', params),
  ],
  [
    /^DELETE repos\/\d+\/pipelines\/(?<number>\d+)\/approve-always$/,
    (t, params) => t('errors.write.revoke_approval', params),
  ],
  [/^POST repos\/\d+\/pipelines\/(?<number>\d+)\/decline$/, (t, params) => t('errors.write.decline_pipeline', params)],
  [
    /^POST repos\/\d+\/pipelines\/(?<number>\d+)\/workflows\/\d+\/cancel$/,
    (t, params) => t('errors.write.cancel_workflow', params),
  ],
  [
    /^POST repos\/\d+\/pipelines\/(?<number>\d+)\/workflows\/\d+\/rerun$/,
    (t, params) => t('errors.write.rerun_workflow', params),
  ],
  [
    /^POST repos\/\d+\/pipelines\/(?<number>\d+)\/workflows\/\d+\/steps\/\d+\/rerun$/,
    (t, params) => t('errors.write.rerun_step', params),
  ],
  [
    /^POST repos\/\d+\/pipelines\/(?<number>\d+)\/workflows\/\d+\/approve$/,
    (t, params) => t('errors.write.approve_workflow', params),
  ],
  [
    /^POST repos\/\d+\/pipelines\/(?<number>\d+)\/workflows\/\d+\/decline$/,
    (t, params) => t('errors.write.decline_workflow', params),
  ],
  [/^POST repos\/\d+\/pipelines\/(?<number>\d+)$/, (t, params) => t('errors.write.restart_pipeline', params)],
  [/^DELETE repos\/\d+\/logs\/(?<number>\d+)\/\d+$/, (t, params) => t('errors.write.delete_logs', params)],
  [/^POST repos\/\d+\/cron\/\d+$/, (t, params) => t('errors.write.run_cron', params)],
  [/^POST agents\/\d+\/restart$/, (t, params) => t('errors.write.restart_agent', params)],
  [/^DELETE agents\/\d+\/restart$/, (t, params) => t('errors.write.cancel_agent_restart', params)],
  [/^POST agents\/restarts$/, (t, params) => t('errors.write.restart_agents', params)],
  [/^POST autoscalers\/\d+\/token$/, (t, params) => t('errors.write.rotate_autoscaler_token', params)],
  [/^POST queue\/pause$/, (t, params) => t('errors.write.pause_queue', params)],
  [/^POST queue\/resume$/, (t, params) => t('errors.write.resume_queue', params)],
  [/^POST queue\/tasks\/[^/]+\/cancel$/, (t, params) => t('errors.write.cancel_task', params)],
  [/^POST queue\/tasks\/cancel$/, (t, params) => t('errors.write.cancel_tasks', params)],
  [/^POST admin\/maintenance\/run$/, (t, params) => t('errors.write.run_maintenance', params)],
  [/^PUT admin\/maintenance\/config(?:\/[^/]+)?$/, (t, params) => t('errors.write.save_maintenance', params)],
  [/^PUT orgs\/\d+\/caches\/bucket$/, (t, params) => t('errors.write.save_bucket', params)],
  [/^DELETE orgs\/\d+\/caches\/bucket$/, (t, params) => t('errors.write.disconnect_bucket', params)],
  [/^PUT admin\/caches\/orgs\/\d+$/, (t, params) => t('errors.write.save_org_cache', params)],
  [/^POST admin\/caches\/cleanup$/, (t, params) => t('errors.write.clean_caches', params)],
  [/^POST user\/integrations\/\d+\/test$/, (t, params) => t('errors.write.test_integration', params)],
  [/^POST user\/watches(?:\/\d+)?\/read$/, (t, params) => t('errors.write.mark_read', params)],
  [/^POST user\/token$/, (t, params) => t('errors.write.reset_token', params)],
  [/^DELETE user\/token$/, (t, params) => t('errors.write.reset_token', params)],
  [/^DELETE user\/identities\/\d+$/, (t, params) => t('errors.write.unlink_identity', params)],
  [/^DELETE user\/forges\/\d+$/, (t, params) => t('errors.write.unlink_forge', params)],
  [/^PATCH user$/, (t, params) => t('errors.write.save_profile', params)],
  [/^POST admin\/notifications\/test$/, (t, params) => t('errors.write.test_smtp', params)],
];

// A plain create, update or delete of a resource, which is named when the path names it.
const WRITE_RESOURCES: [RegExp, WriteTitle][] = [
  [/(?:^|\/)secrets(?:\/(?<name>[^/]+))?$/, (t) => t('errors.write.resource.secret')],
  [/^secret-targets\/\d+\/targets(?:\/\d+)?$/, (t) => t('errors.write.resource.secret_target')],
  [/(?:^|\/)registries(?:\/(?<name>[^/]+))?$/, (t) => t('errors.write.resource.registry')],
  [/\/cron(?:\/\d+)?$/, (t) => t('errors.write.resource.cron')],
  [/^(?:orgs\/\d+\/)?agents(?:\/\d+)?$/, (t) => t('errors.write.resource.agent')],
  [/^autoscalers(?:\/\d+)?$/, (t) => t('errors.write.resource.autoscaler')],
  [/^forges(?:\/\d+)?$/, (t) => t('errors.write.resource.forge')],
  [/^users(?:\/(?<name>[^/]+))?$/, (t) => t('errors.write.resource.user')],
  [/^orgs\/\d+$/, (t) => t('errors.write.resource.org')],
  [/^user\/access-tokens(?:\/[^/]+)?$/, (t) => t('errors.write.resource.access_token')],
  [/^user\/integrations(?:\/\d+)?$/, (t) => t('errors.write.resource.integration')],
  [/(?:^|\/)watches(?:\/\d+)?$/, (t) => t('errors.write.resource.watch')],
  [/\/caches(?:\/\d+)?$/, (t) => t('errors.write.resource.cache')],
  [/^admin\/caches\/orgs\/\d+$/, (t) => t('errors.write.resource.cache')],
];

const WRITE_VERBS: Record<string, WriteTitle> = {
  POST: (t, params) => t('errors.write.create', params),
  PATCH: (t, params) => t('errors.write.update', params),
  PUT: (t, params) => t('errors.write.update', params),
  DELETE: (t, params) => t('errors.write.delete', params),
};

function namedGroups(match: RegExpExecArray): Record<string, string> {
  return Object.fromEntries(
    Object.entries(match.groups ?? {})
      .filter(([, value]) => value !== undefined)
      .map(([key, value]) => [key, decodeURIComponent(value)]),
  );
}

// Names the write that failed, going by its method and path, so the title of the toast
// says what did not happen. Undefined for a read, or for a write this does not know.
export function failedWriteTitle(method: string | undefined, url: string, t: Translate): string | undefined {
  const verb = method === undefined ? undefined : WRITE_VERBS[method];
  if (verb === undefined) return undefined;
  const path = url.replace(QUERY_REGEX, '').replace(API_PREFIX_REGEX, '');

  const request = `${method} ${path}`;
  for (const [pattern, title] of WRITE_ACTIONS) {
    const match = pattern.exec(request);
    if (match) return title(t, namedGroups(match));
  }

  for (const [pattern, noun] of WRITE_RESOURCES) {
    const match = pattern.exec(path);
    if (match) {
      const { name } = namedGroups(match);
      return verb(t, { target: name ? `${noun(t)} ${name}` : noun(t) });
    }
  }
  return undefined;
}

export function isNotFoundError(error: unknown): boolean {
  return error instanceof ApiRequestError && error.status === 404;
}
