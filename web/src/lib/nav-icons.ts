import type { IconNames } from '~/components/atomic/Icon.types';

// One icon per destination, so the sidebar and the command palette give a page the same one.
export const NAV_ICONS: Record<string, IconNames> = {
  repos: 'repo',
  agents: 'agent',
  autoscalers: 'autoscaler',
  user: 'settings2',
  'user-secrets': 'secret',
  'user-registries': 'docker',
  'user-access-tokens': 'ph:identification-badge',
  'user-crons': 'ph:clock',
  'user-watching': 'ph:bell',
  'user-cli-and-api': 'console',
  'user-agents': 'agent',
  'user-global-agents': 'agent',
  'user-metrics': 'graph',
  'user-integrations': 'ph:plug',
  'admin-settings-maintenance': 'progress-wrench-outline',
  'admin-settings-secrets': 'secret',
  'admin-settings-registries': 'docker',
  'admin-settings-repos': 'repo',
  'admin-settings-entities': 'user',
  'admin-settings-queue': 'tasks',
  'admin-settings-caches': 'cache',
  'admin-settings-notifications': 'email-outline',
};
