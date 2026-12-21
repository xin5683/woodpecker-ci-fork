import type { Component } from 'vue';
import { createRouter, createWebHistory } from 'vue-router';
import type { RouteRecordRaw } from 'vue-router';

import useConfig from '~/compositions/useConfig';
import { firstAdminRoute } from '~/compositions/usePermissions';
import useUserConfig from '~/compositions/useUserConfig';
import { chunkLoadFailure, handleChunkLoadError, isChunkLoadError } from '~/lib/chunk-load';
import { needsForgeLink } from '~/lib/forgeLinkGuard';
import { safeRedirectPath } from '~/lib/redirect';
import { installRouteViewTransitions } from '~/lib/route-view-transitions';
import { useAuthStore } from '~/store/auth';

const { rootPath } = useConfig();
const routes: RouteRecordRaw[] = [
  {
    path: `${rootPath}/`,
    name: 'home',
    redirect: `${rootPath}/repos`,
  },
  {
    path: `${rootPath}/agents`,
    name: 'agents',
    component: (): Component => import('~/views/Agents.vue'),
    meta: { authentication: 'required' },
  },
  {
    path: `${rootPath}/agents/:id`,
    name: 'admin-agent-detail',
    component: (): Component => import('~/views/admin/AgentDetail.vue'),
    meta: { authentication: 'required' },
  },
  {
    path: `${rootPath}/autoscalers`,
    name: 'autoscalers',
    component: (): Component => import('~/views/Autoscalers.vue'),
    meta: { authentication: 'required' },
  },
  {
    path: `${rootPath}/autoscalers/:id`,
    name: 'admin-autoscaler-detail',
    component: (): Component => import('~/views/admin/AutoscalerDetail.vue'),
    meta: { authentication: 'required' },
  },
  {
    path: `${rootPath}/repos`,
    component: (): Component => import('~/views/RouterView.vue'),
    children: [
      {
        path: '',
        name: 'repos',
        component: (): Component => import('~/views/Repos.vue'),
        // No authentication required - anonymous users can browse public repos
      },
      {
        path: 'add',
        name: 'repo-add',
        redirect: { name: 'repos' },
      },
      {
        path: ':repoId',
        name: 'repo-wrapper',
        component: (): Component => import('~/views/repo/RepoWrapper.vue'),
        props: true,
        children: [
          {
            path: '',
            name: 'repo',
            component: (): Component => import('~/views/repo/RepoPipelines.vue'),
            meta: { repoHeader: true },
          },
          {
            path: 'pipeline/:pipelineId',
            component: (): Component => import('~/views/repo/pipeline/PipelineWrapper.vue'),
            // Its children are tabs of one page; see lib/route-view-transitions.ts
            meta: { tabs: true },
            props: true,
            children: [
              {
                path: ':stepId?',
                name: 'repo-pipeline',
                component: (): Component => import('~/views/repo/pipeline/Pipeline.vue'),
                props: true,
              },
              {
                path: 'graph',
                name: 'repo-pipeline-graph',
                component: (): Component => import('~/views/repo/pipeline/PipelineGraph.vue'),
              },
              {
                path: 'changed-files',
                name: 'repo-pipeline-changed-files',
                component: (): Component => import('~/views/repo/pipeline/PipelineChangedFiles.vue'),
              },
              {
                path: 'artifacts',
                name: 'repo-pipeline-artifacts',
                component: (): Component => import('~/views/repo/pipeline/PipelineArtifacts.vue'),
              },
              {
                path: 'config',
                name: 'repo-pipeline-config',
                component: (): Component => import('~/views/repo/pipeline/PipelineConfig.vue'),
                props: true,
              },
              {
                path: 'errors',
                name: 'repo-pipeline-errors',
                component: (): Component => import('~/views/repo/pipeline/PipelineErrors.vue'),
                props: true,
              },
              {
                path: 'metadata',
                name: 'repo-pipeline-metadata',
                component: (): Component => import('~/views/repo/pipeline/PipelineMetadata.vue'),
                props: true,
              },
            ],
          },
          {
            path: 'settings',
            component: (): Component => import('~/views/repo/settings/RepoSettings.vue'),
            meta: { authentication: 'required', tabs: true },
            props: true,
            children: [
              {
                path: '',
                name: 'repo-settings',
                component: (): Component => import('~/views/repo/settings/General.vue'),
                props: true,
              },
              {
                path: 'secrets',
                name: 'repo-settings-secrets',
                component: (): Component => import('~/views/repo/settings/Secrets.vue'),
                props: true,
              },
              {
                path: 'registries',
                name: 'repo-settings-registries',
                component: (): Component => import('~/views/repo/settings/Registries.vue'),
                props: true,
              },
              {
                path: 'notify-webhooks',
                name: 'repo-settings-notify-webhooks',
                component: (): Component => import('~/views/repo/settings/NotifyWebhooks.vue'),
                props: true,
              },
              {
                path: 'crons',
                name: 'repo-settings-crons',
                component: (): Component => import('~/views/repo/settings/Crons.vue'),
                props: true,
              },
              {
                path: 'caches',
                name: 'repo-settings-caches',
                component: (): Component => import('~/views/repo/settings/Caches.vue'),
                props: true,
              },
              {
                path: 'badge',
                name: 'repo-settings-badge',
                component: (): Component => import('~/views/repo/settings/Badge.vue'),
                props: true,
              },
              {
                path: 'watches',
                name: 'repo-settings-notifications',
                component: (): Component => import('~/views/repo/settings/Notifications.vue'),
                props: true,
              },
              {
                path: 'notifications',
                redirect: { name: 'repo-settings-notifications' },
              },
              {
                path: 'actions',
                name: 'repo-settings-actions',
                component: (): Component => import('~/views/repo/settings/Actions.vue'),
                props: true,
              },
            ],
          },
        ],
      },
      {
        path: ':repoOwner/:repoName/:pathMatch(.*)*',
        component: (): Component => import('~/views/repo/RepoDeprecatedRedirect.vue'),
        props: true,
      },
    ],
  },
  {
    path: `${rootPath}/orgs/:orgId`,
    component: (): Component => import('~/views/org/OrgWrapper.vue'),
    props: true,
    children: [
      {
        path: '',
        name: 'org',
        component: (): Component => import('~/views/org/OrgRepos.vue'),
        props: true,
      },
      {
        path: 'settings',
        component: (): Component => import('~/views/org/settings/OrgSettingsWrapper.vue'),
        meta: { authentication: 'required', tabs: true },
        props: true,
        children: [
          {
            path: '',
            name: 'org-settings',
            redirect: { name: 'org-settings-secrets' },
          },
          {
            path: 'secrets',
            name: 'org-settings-secrets',
            component: (): Component => import('~/views/org/settings/OrgSecrets.vue'),
            props: true,
          },
          {
            path: 'registries',
            name: 'org-settings-registries',
            component: (): Component => import('~/views/org/settings/OrgRegistries.vue'),
            props: true,
          },
          {
            path: 'notify-webhooks',
            name: 'org-settings-notify-webhooks',
            component: (): Component => import('~/views/org/settings/OrgNotifyWebhooks.vue'),
            props: true,
          },
          {
            path: 'agents',
            name: 'org-settings-agents',
            component: (): Component => import('~/views/org/settings/OrgAgents.vue'),
            props: true,
          },
          {
            path: 'caches',
            name: 'org-settings-caches',
            component: (): Component => import('~/views/org/settings/OrgCaches.vue'),
            props: true,
          },
        ],
      },
    ],
  },
  {
    path: `${rootPath}/org/:orgName/:pathMatch(.*)*`,
    component: (): Component => import('~/views/org/OrgDeprecatedRedirect.vue'),
    props: true,
  },
  {
    path: `${rootPath}/user`,
    component: (): Component => import('~/views/user/UserWrapperSidebar.vue'),
    meta: { authentication: 'required', tabs: true },
    props: true,
    children: [
      {
        path: '',
        name: 'user',
        component: (): Component => import('~/views/user/UserGeneral.vue'),
        props: true,
      },
      {
        path: 'secrets',
        name: 'user-secrets',
        component: (): Component => import('~/views/user/UserSecrets.vue'),
        props: true,
      },
      {
        path: 'registries',
        name: 'user-registries',
        component: (): Component => import('~/views/user/UserRegistries.vue'),
        props: true,
      },
      {
        path: 'crons',
        name: 'user-crons',
        component: (): Component => import('~/views/user/UserCrons.vue'),
        props: true,
      },
      {
        path: 'watches',
        name: 'user-watching',
        component: (): Component => import('~/views/user/UserWatching.vue'),
        props: true,
      },
      {
        path: 'watching',
        redirect: { name: 'user-watching' },
      },
      {
        path: 'cli-and-api',
        name: 'user-cli-and-api',
        component: (): Component => import('~/views/user/UserCLIAndAPI.vue'),
        props: true,
      },
      {
        path: 'access-tokens',
        name: 'user-access-tokens',
        component: (): Component => import('~/views/user/UserAccessTokens.vue'),
        props: true,
      },
      {
        path: 'agents',
        name: 'user-agents',
        component: (): Component => import('~/views/user/UserAgents.vue'),
        props: true,
      },
      {
        path: 'global-agents',
        name: 'user-global-agents',
        component: (): Component => import('~/views/user/GlobalAgents.vue'),
        props: true,
      },
      {
        path: 'metrics',
        name: 'user-metrics',
        component: (): Component => import('~/views/user/UserMetrics.vue'),
        props: true,
      },
      {
        path: 'integrations',
        name: 'user-integrations',
        component: (): Component => import('~/views/user/UserIntegrations.vue'),
        props: true,
      },
      {
        path: 'info',
        name: 'user-info',
        redirect: { name: 'user' },
      },
    ],
  },

  {
    path: `${rootPath}/admin`,
    component: (): Component => import('~/views/user/UserWrapperSidebar.vue'),
    props: true,
    meta: { authentication: 'required', tabs: true },
    children: [
      {
        path: '',
        name: 'admin-settings',
        // Land on the first admin page the user can see, not on one that would answer 403.
        // The initial navigation resolves this before Pinia is installed, so read the injected user directly.
        redirect: () => ({
          name: firstAdminRoute((p) => useConfig().user?.permissions?.includes(p) ?? false) ?? 'home',
        }),
      },
      {
        path: 'secrets',
        name: 'admin-settings-secrets',
        component: (): Component => import('~/views/admin/AdminSecrets.vue'),
        props: true,
      },
      {
        path: 'registries',
        name: 'admin-settings-registries',
        component: (): Component => import('~/views/admin/AdminRegistries.vue'),
        props: true,
      },
      {
        path: 'repos',
        name: 'admin-settings-repos',
        component: (): Component => import('~/views/admin/AdminRepos.vue'),
        props: true,
      },
      {
        path: 'entities',
        name: 'admin-settings-entities',
        component: (): Component => import('~/views/admin/AdminEntities.vue'),
        props: true,
      },
      {
        path: 'agents',
        name: 'admin-settings-agents',
        redirect: { name: 'agents' },
      },
      {
        path: 'autoscalers',
        name: 'admin-settings-autoscalers',
        component: (): Component => import('~/views/admin/AdminAutoscalers.vue'),
        props: true,
      },
      {
        path: 'queue',
        name: 'admin-settings-queue',
        component: (): Component => import('~/views/admin/AdminQueue.vue'),
        props: true,
      },
      {
        path: 'metrics',
        name: 'admin-settings-metrics',
        redirect: { name: 'user-metrics' },
      },
      {
        path: 'maintenance',
        name: 'admin-settings-maintenance',
        component: (): Component => import('~/views/admin/AdminMaintenance.vue'),
        props: true,
      },
      {
        path: 'caches',
        name: 'admin-settings-caches',
        component: (): Component => import('~/views/admin/AdminCaches.vue'),
        props: true,
      },
      {
        path: 'notifications',
        name: 'admin-settings-notifications',
        component: (): Component => import('~/views/admin/AdminNotifications.vue'),
        props: true,
      },
    ],
  },
  {
    path: `${rootPath}/app-login`,
    name: 'app-login',
    component: (): Component => import('~/views/AppLogin.vue'),
    meta: { authentication: 'required', blank: true },
  },
  {
    path: `${rootPath}/login`,
    name: 'login',
    component: (): Component => import('~/views/Login.vue'),
    meta: { blank: true },
    props: true,
  },
  {
    path: `${rootPath}/repos/:repoId/pipeline/:pipelineId/graph/window`,
    name: 'repo-pipeline-graph-window',
    component: (): Component => import('~/views/repo/pipeline/PipelineGraphWindow.vue'),
    meta: { blank: true },
    props: true,
  },

  // TODO: deprecated routes => remove after some time
  {
    path: `${rootPath}/:ownerOrOrgId`,
    redirect: (route) => ({ name: 'org', params: { orgId: route.params.ownerOrOrgId } }),
  },
  {
    path: `${rootPath}/:repoOwner/:repoName/:pathMatch(.*)*`,
    component: (): Component => import('~/views/repo/RepoDeprecatedRedirect.vue'),
    props: true,
  },

  // not found handler
  {
    path: `${rootPath}/:pathMatch(.*)*`,
    name: 'not-found',
    component: (): Component => import('~/views/NotFound.vue'),
  },
];

const router = createRouter({
  history: createWebHistory(),
  routes,
});

router.beforeEach(async (to, _, next) => {
  const config = useUserConfig();
  const { redirectUrl } = config.userConfig.value;
  if (redirectUrl !== '' && to.name !== 'login') {
    config.setUserConfig('redirectUrl', '');

    // Reset auth store session state after successful login
    const authStore = useAuthStore();
    authStore.resetSessionState();

    // Clear any existing notifications when redirecting after successful login
    window.dispatchEvent(new CustomEvent('clearNotifications'));
    // The stored URL comes from the login page query, so only follow it to an
    // in-app page that does not lead back into the sign-in flow.
    next(safeRedirectPath(redirectUrl, rootPath) ?? `${rootPath}/`);
    return;
  }

  const authStore = useAuthStore();
  const authenticationRequired = to.matched.some((record) => record.meta.authentication === 'required');
  if (authenticationRequired && !authStore.isAuthenticated) {
    next({ name: 'login', query: { url: to.fullPath } });
    return;
  }

  const appConfig = useConfig();
  if (
    needsForgeLink(
      to.path,
      appConfig.rootPath,
      authStore.isAuthenticated,
      appConfig.auth.forge_count,
      appConfig.auth.oidc.enabled || appConfig.auth.ldap.enabled,
    )
  ) {
    next({ name: 'login', query: { link: 'true', required: 'true' } });
    return;
  }

  next();
});

// A tab left open across an upgrade asks for chunks the server no longer has. One reload
// picks up the new assets. If that does not help, the app says so instead of reloading.
// eslint-disable-next-line promise/prefer-await-to-callbacks -- Vue Router API requires callback
router.onError((error: Error, to) => {
  if (isChunkLoadError(error)) {
    handleChunkLoadError(error, to.fullPath);
  }
});

installRouteViewTransitions(router);

router.afterEach((_to, _from, failure) => {
  if (!failure) {
    chunkLoadFailure.value = undefined;
  }
});

export default router;
