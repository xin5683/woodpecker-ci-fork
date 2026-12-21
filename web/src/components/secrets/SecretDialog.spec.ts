import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { computed, ref } from 'vue';

import SecretDialog from './SecretDialog.vue';
import { WebhookEvents } from '~/lib/api/types';

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({
    getActiveRepos: vi.fn().mockResolvedValue([]),
    getUserOrgs: vi.fn().mockResolvedValue([]),
    getSecretTargets: vi.fn().mockResolvedValue([]),
  }),
}));

vi.mock('~/compositions/usePermissions', () => ({
  default: () => ({ can: () => true }),
}));

vi.mock('~/compositions/useForges', () => ({
  useForges: () => ({ forges: computed(() => []), getForgeById: () => undefined }),
}));

vi.mock('~/compositions/useTheme', () => ({
  useTheme: () => ({ theme: ref('light') }),
}));

function mountDialog(props: Record<string, unknown> = {}) {
  return mount(SecretDialog, {
    props: { open: true, hideTrigger: true, lockScope: true, ...props },
    attachTo: document.body,
  });
}

function restrictionsTrigger() {
  return document.querySelector<HTMLButtonElement>('[data-slot="collapsible-trigger"]')!;
}

function eventCheckbox(event: WebhookEvents) {
  return document.querySelector<HTMLButtonElement>(`#event-${event}`)!;
}

function fill(name: string, value: string) {
  const element = document.querySelector<HTMLInputElement | HTMLTextAreaElement>(`[name="${name}"]`)!;
  element.value = value;
  element.dispatchEvent(new Event('input', { bubbles: true }));
}

describe('secret dialog', () => {
  // A closing dialog leaves its portal behind, which would otherwise answer the next test's queries.
  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('summarizes the default restrictions in a closed section', async () => {
    const wrapper = mountDialog();
    await flushPromises();

    expect(restrictionsTrigger().getAttribute('aria-expanded')).toBe('false');
    expect(restrictionsTrigger().textContent).toContain('secrets.restrictions.any_image');

    wrapper.unmount();
  });

  it.each([
    ['plugin images', { images: ['codefloe.com/crowci/buildx'], events: [WebhookEvents.Push] }],
    ['extra events', { images: [], events: [WebhookEvents.Push, WebhookEvents.Tag] }],
  ])('opens the section when a secret has %s', async (_, restrictions) => {
    const wrapper = mountDialog({ secret: { id: 1, name: 'token', ...restrictions } });
    await flushPromises();

    expect(restrictionsTrigger().getAttribute('aria-expanded')).toBe('true');

    wrapper.unmount();
  });

  it('opens a closed section that hides an invalid field on submit', async () => {
    const wrapper = mountDialog();
    await flushPromises();

    restrictionsTrigger().click();
    await flushPromises();
    eventCheckbox(WebhookEvents.Push).click();
    await flushPromises();
    restrictionsTrigger().click();
    await flushPromises();
    expect(restrictionsTrigger().getAttribute('aria-expanded')).toBe('false');

    fill('name', 'token');
    fill('value', 'hunter2');
    document.querySelector<HTMLFormElement>('#secretForm')!.requestSubmit();

    await vi.waitFor(() => expect(restrictionsTrigger().getAttribute('aria-expanded')).toBe('true'));
    expect(wrapper.emitted('save')).toBeUndefined();

    wrapper.unmount();
  });

  it('keeps the event row hook and submits the picked events', async () => {
    const wrapper = mountDialog();
    await flushPromises();

    expect(document.querySelectorAll('[data-testid="secret-event-row"]')).toHaveLength(7);

    eventCheckbox(WebhookEvents.Tag).click();
    await flushPromises();
    fill('name', 'token');
    fill('value', 'hunter2');
    document.querySelector<HTMLFormElement>('#secretForm')!.requestSubmit();

    await vi.waitFor(() => expect(wrapper.emitted('save')).toHaveLength(1));
    const saved = wrapper.emitted('save')?.[0]?.[0] as { events: WebhookEvents[] };
    expect(saved.events).toEqual([WebhookEvents.Push, WebhookEvents.Tag]);

    wrapper.unmount();
  });
});
