import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import type { Agent } from '~/lib/api/types';

import AgentStatus from './AgentStatus.vue';

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

describe('retired agent status', () => {
  it('shows permanent retirement even if the last health report was recent', () => {
    const wrapper = mount(AgentStatus, {
      props: {
        agent: { retired: true, last_contact: Date.now() / 1000, workflow_polling_healthy: true } as Agent,
      },
    });
    expect(wrapper.text()).toContain('admin.settings.agents.status.label_retired');
    expect(wrapper.attributes('title')).toBe('admin.settings.agents.status.retired');
  });
});
