import { mount } from '@vue/test-utils';
import type { VueWrapper } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import PipelineQuickActions from './PipelineQuickActions.vue';

vi.mock('./pipeline-status', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./pipeline-status')>()),
  usePipelineStatusLabels: () => ({ failure: 'Failed', running: 'Running', blocked: 'Awaiting approval' }),
}));

let wrapper: VueWrapper<InstanceType<typeof PipelineQuickActions>>;

function mountActions(events: string[] = []) {
  return mount(PipelineQuickActions, {
    props: {
      status: '',
      'onUpdate:status': async (value: string) => wrapper.setProps({ status: value }),
      events,
      'onUpdate:events': async (value: string[]) => wrapper.setProps({ events: value }),
    },
    global: { mocks: { $t: (key: string) => key } },
  });
}

const statusButton = (label: string) => wrapper.findAll('button').find((b) => b.text().includes(label))!;

describe('pipelineQuickActions', () => {
  it('toggles a status on and back off', async () => {
    wrapper = mountActions();
    await statusButton('Failed').trigger('click');
    expect(wrapper.props().status).toBe('failure');
    expect(statusButton('Failed').attributes('aria-pressed')).toBe('true');

    await statusButton('Failed').trigger('click');
    expect(wrapper.props().status).toBe('');
  });

  it('toggles the deploy event filter and keeps other events', async () => {
    wrapper = mountActions(['push']);
    const deploys = () => wrapper.find('[data-testid="quick-deploys"]');
    expect(deploys().attributes('aria-pressed')).toBe('false');

    await deploys().trigger('click');
    expect(wrapper.props().events).toEqual(['push', 'deployment']);
    expect(deploys().attributes('aria-pressed')).toBe('true');

    await deploys().trigger('click');
    expect(wrapper.props().events).toEqual(['push']);
  });

  it('keeps the running icon still', () => {
    wrapper = mountActions();
    expect(statusButton('Running').find('.animate-spin').exists()).toBe(false);
  });
});
