import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';

import en from '~/assets/locales/en.json';
import type { NotifyWebhook } from '~/lib/api/types';

import NotifyWebhookSettings from './NotifyWebhookSettings.vue';

const getNotifyWebhooks = vi.fn();
const createNotifyWebhook = vi.fn();
const updateNotifyWebhook = vi.fn();
const deleteNotifyWebhook = vi.fn();
const testNotifyWebhook = vi.fn();
const notify = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({
    getNotifyWebhooks,
    createNotifyWebhook,
    updateNotifyWebhook,
    deleteNotifyWebhook,
    testNotifyWebhook,
  }),
}));

vi.mock('~/compositions/useNotifications', () => ({
  default: () => ({ notify }),
}));

const hook: NotifyWebhook = {
  id: 3,
  org_id: 0,
  repo_id: 7,
  name: 'Team chat',
  host: 'discord.com',
  has_secret: false,
  format: 'discord',
  events: ['failure', 'status_change'],
  trigger_events: ['push', 'pull_request'],
  target: 'main',
  enabled: true,
  last_delivery: Math.floor(Date.now() / 1000) - 60,
  last_status: 404,
  last_error: 'the webhook answered 404 Not Found',
  created: 0,
  updated: 0,
};

function mountSettings() {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  return mount(NotifyWebhookSettings, {
    props: { scope: { type: 'repo', id: 7 } },
    attachTo: document.body,
    global: {
      plugins: [i18n],
      stubs: {
        Settings: { template: '<div><slot name="headerActions" /><slot /></div>' },
        RowActions: {
          props: ['actions'],
          template:
            '<div><button v-for="a in actions" :key="a.label" :data-action="a.label" @click="a.onSelect()">{{ a.label }}</button></div>',
        },
      },
    },
  });
}

function bodyEl<T extends Element>(selector: string): T {
  const el = document.body.querySelector<T>(selector);
  if (!el) throw new Error(`${selector} not found`);
  return el;
}

describe('notification webhook settings', () => {
  beforeEach(() => {
    for (const fn of [getNotifyWebhooks, createNotifyWebhook, updateNotifyWebhook, testNotifyWebhook, notify]) {
      fn.mockReset();
    }
  });

  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('lists webhooks with their coverage and the last delivery error', async () => {
    getNotifyWebhooks.mockResolvedValue([hook]);
    const wrapper = mountSettings();
    await flushPromises();

    expect(getNotifyWebhooks).toHaveBeenCalledWith({ type: 'repo', id: 7 });
    const row = wrapper.get('[data-testid="notify-webhook-row"]');
    expect(row.text()).toContain('Team chat');
    expect(row.text()).toContain('Discord, discord.com');
    expect(row.text()).toContain('Push, Pull request on main');
    expect(row.text()).toContain('Status changes');
    expect(row.get('[data-testid="notify-webhook-delivery"]').text()).toContain('404 Not Found');
    wrapper.unmount();
  });

  it('shows an empty state', async () => {
    getNotifyWebhooks.mockResolvedValue([]);
    const wrapper = mountSettings();
    await flushPromises();

    expect(wrapper.text()).toContain('No notification webhooks yet.');
    wrapper.unmount();
  });

  it('sends a test message and reports the failure', async () => {
    getNotifyWebhooks.mockResolvedValue([hook]);
    testNotifyWebhook.mockResolvedValue({ status: 404, error: 'the webhook answered 404 Not Found' });
    const wrapper = mountSettings();
    await flushPromises();

    await wrapper.get('[data-action="Send test message"]').trigger('click');
    await flushPromises();

    expect(testNotifyWebhook).toHaveBeenCalledWith({ type: 'repo', id: 7 }, 3);
    expect(notify).toHaveBeenLastCalledWith(
      expect.objectContaining({ type: 'error', text: 'the webhook answered 404 Not Found' }),
    );
    expect(getNotifyWebhooks).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });

  it('creates a webhook from the dialog', async () => {
    getNotifyWebhooks.mockResolvedValue([]);
    createNotifyWebhook.mockResolvedValue(hook);
    const wrapper = mountSettings();
    await flushPromises();

    await wrapper.get('[data-testid="notify-webhook-add"]').trigger('click');
    await flushPromises();

    const name = bodyEl<HTMLInputElement>('[data-testid="notify-webhook-name"]');
    name.value = 'Team chat';
    name.dispatchEvent(new Event('input'));
    const url = bodyEl<HTMLInputElement>('[data-testid="notify-webhook-url"]');
    url.value = ' https://discord.com/api/webhooks/1/token ';
    url.dispatchEvent(new Event('input'));
    await flushPromises();

    bodyEl<HTMLButtonElement>('[data-testid="notify-webhook-save"]').click();
    await flushPromises();

    expect(createNotifyWebhook).toHaveBeenCalledWith(
      { type: 'repo', id: 7 },
      {
        name: 'Team chat',
        url: 'https://discord.com/api/webhooks/1/token',
        secret: undefined,
        format: 'discord',
        events: ['failure'],
        trigger_events: [],
        target: '',
        enabled: true,
      },
    );
    expect(notify).toHaveBeenLastCalledWith(expect.objectContaining({ type: 'success' }));
    wrapper.unmount();
  });

  it('covers several events with one webhook', async () => {
    getNotifyWebhooks.mockResolvedValue([{ ...hook, trigger_events: ['push'], target: 'main' }]);
    updateNotifyWebhook.mockResolvedValue(hook);
    const wrapper = mountSettings();
    await flushPromises();

    await wrapper.get('[data-action="Edit"]').trigger('click');
    await flushPromises();
    const click = async (testid: string) => {
      bodyEl<HTMLButtonElement>(`[data-testid="${testid}"]`).click();
      await flushPromises();
    };
    const target = () => document.body.querySelector<HTMLInputElement>('[data-testid="notify-webhook-target"]');
    const statusChange = () => document.body.querySelector('[data-testid="notify-webhook-event-status_change"]');

    // push and pull requests share a branch
    await click('notify-webhook-trigger-pull_request');
    expect(target()?.value).toBe('main');
    expect(statusChange()).not.toBeNull();
    expect(bodyEl('[data-testid="notify-webhook-pull-hint"]').textContent).toContain('cover the other events');

    // tags have no branch, so the target goes away
    await click('notify-webhook-trigger-tag');
    expect(target()).toBeNull();

    // pull requests alone cannot send status changes
    await click('notify-webhook-trigger-push');
    await click('notify-webhook-trigger-tag');
    expect(statusChange()).toBeNull();
    expect(bodyEl('[data-testid="notify-webhook-pull-hint"]').textContent).toContain('not status changes');

    await click('notify-webhook-save');
    expect(updateNotifyWebhook).toHaveBeenCalledWith(
      { type: 'repo', id: 7 },
      3,
      expect.objectContaining({ events: ['failure'], trigger_events: ['pull_request'], target: 'main' }),
    );
    wrapper.unmount();
  });

  it('keeps the stored URL when editing without a new one', async () => {
    getNotifyWebhooks.mockResolvedValue([hook]);
    updateNotifyWebhook.mockResolvedValue(hook);
    const wrapper = mountSettings();
    await flushPromises();

    await wrapper.get('[data-action="Edit"]').trigger('click');
    await flushPromises();
    expect(bodyEl<HTMLInputElement>('[data-testid="notify-webhook-url"]').placeholder).toContain('discord.com');

    bodyEl<HTMLButtonElement>('[data-testid="notify-webhook-save"]').click();
    await flushPromises();

    expect(updateNotifyWebhook).toHaveBeenCalledWith({ type: 'repo', id: 7 }, 3, {
      name: 'Team chat',
      format: 'discord',
      events: ['failure', 'status_change'],
      trigger_events: ['push', 'pull_request'],
      target: 'main',
      enabled: true,
    });
    wrapper.unmount();
  });
});
