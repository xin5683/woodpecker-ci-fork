import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import UserAvatar from './UserAvatar.vue';

vi.mock('~/compositions/useApiClient', () => ({ default: () => ({}) }));

describe('userAvatar', () => {
  it.each([
    ['j-chen', 'JC'],
    ['alice', 'AL'],
    ['', '?'],
    ['a.b_c', 'AB'],
  ])('uses readable initials for %s', (username, expected) => {
    const wrapper = mount(UserAvatar, {
      props: { username, avatarUrl: '' },
      global: { mocks: { $t: (key: string) => key } },
    });
    expect(wrapper.find('[data-slot=avatar-fallback]').text()).toBe(expected);
  });
  it('renders labelled initials instead of an empty image', () => {
    const wrapper = mount(UserAvatar, {
      props: { username: 'sofia-l', avatarUrl: '' },
      global: { mocks: { $t: (key: string) => key } },
    });
    expect(wrapper.find('img').exists()).toBe(false);
    expect(wrapper.find('[aria-label="sofia-l"]').text()).toBe('SL');
  });
});
