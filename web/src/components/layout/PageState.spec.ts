import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import { ApiRequestError } from '~/lib/api/client';

import PageState from './PageState.vue';

function render(props: InstanceType<typeof PageState>['$props']) {
  return mount(PageState, {
    props,
    slots: { default: '<p id="content" />', empty: '<p id="empty" />', skeleton: '<p id="skeleton" />' },
  });
}

describe('pageState', () => {
  it('shows the skeleton, not the empty state, while the first load runs', () => {
    const wrapper = render({ loading: true, empty: true });
    expect(wrapper.find('#skeleton').exists()).toBe(true);
    expect(wrapper.find('#empty').exists()).toBe(false);
    expect(wrapper.find('[role=status]').attributes('aria-busy')).toBe('true');
  });

  it('never shows a failed load as an empty list', async () => {
    const wrapper = render({ empty: true, error: new ApiRequestError('boom', 500) });
    expect(wrapper.find('#empty').exists()).toBe(false);
    expect(wrapper.find('[role=alert]').text()).toContain('page_state.reason_server');
    expect(wrapper.find('details').text()).toContain('500: boom');

    await wrapper.find('button').trigger('click');
    expect(wrapper.emitted('retry')).toHaveLength(1);
  });

  it('shows the empty state once the load has settled', () => {
    const wrapper = render({ empty: true });
    expect(wrapper.find('#empty').exists()).toBe(true);
  });

  it('keeps content on screen and adds a notice when a refresh fails', () => {
    const wrapper = render({ error: new Error('offline') });
    expect(wrapper.find('#content').exists()).toBe(true);
    expect(wrapper.find('[role=alert]').text()).toContain('page_state.reason_network');
  });
});
