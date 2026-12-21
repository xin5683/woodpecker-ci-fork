import { describe, expect, it } from 'vitest';

import { WebhookEvents } from '~/lib/api/types';

import { webhookEventLabel } from './event-label';

describe('webhookEventLabel', () => {
  it('names every known event', () => {
    for (const event of Object.values(WebhookEvents)) {
      expect(webhookEventLabel(event, (key) => key)).toMatch(/^repo\.pipeline\.event\./);
    }
  });

  it('falls back to the event for one the UI does not know', () => {
    expect(webhookEventLabel('something_new', (key) => key)).toBe('something_new');
  });
});
