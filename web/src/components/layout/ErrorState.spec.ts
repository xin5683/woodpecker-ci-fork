import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import { ApiRequestError } from '~/lib/api/client';

import ErrorState from './ErrorState.vue';

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('~/lib/toast-stack', () => ({ dismissAllToasts: vi.fn(), registerErrorState: () => () => {} }));

function mountState(props: Record<string, unknown>, attrs: Record<string, unknown> = {}) {
  return mount(ErrorState, {
    props: { error: new Error('boom'), ...props },
    attrs,
    global: { mocks: { $t: (key: string) => key } },
  });
}

describe('error state', () => {
  it('keeps a page-level state its own height, whatever its parent asks for', () => {
    const root = mountState({ page: true }, { class: 'flex-1' }).get('[data-testid="error-state"]');

    expect(root.classes()).toEqual(expect.arrayContaining(['h-fit!', 'flex-none!']));
  });

  it('does not let the message column push the retry button away', () => {
    const wrapper = mountState({ page: true });

    expect(wrapper.find('.max-w-prose').classes()).not.toContain('flex-1');
  });

  it('marks the technical details as a disclosure', () => {
    expect(mountState({}).find('summary svg').exists()).toBe(true);
  });

  it('gives the explanation of the server as the reason of a 503', () => {
    const explanation = 'The forge could not be reached. Try again later.';
    const wrapper = mountState({ error: new ApiRequestError(explanation, 503, undefined, explanation) });

    expect(wrapper.get('[data-testid="error-state-reason"]').text()).toBe(explanation);
    expect(wrapper.get('code').text()).toBe(`503: ${explanation}`);
  });

  it('keeps the general reason for a 503 that explains nothing', () => {
    const wrapper = mountState({ error: new ApiRequestError('Service Unavailable', 503) });

    expect(wrapper.get('[data-testid="error-state-reason"]').text()).toBe('page_state.reason_server');
  });

  it('keeps the general reason for any other server error', () => {
    const explanation = 'Error listing secret targets: sql: database is closed';
    const wrapper = mountState({ error: new ApiRequestError(explanation, 500, undefined, explanation) });

    expect(wrapper.get('[data-testid="error-state-reason"]').text()).toBe('page_state.reason_server');
    expect(wrapper.get('code').text()).toBe(`500: ${explanation}`);
  });
});
