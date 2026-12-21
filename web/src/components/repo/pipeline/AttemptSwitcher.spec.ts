import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import AttemptSwitcher from './AttemptSwitcher.vue';

const runs = [
  { id: 1, attempt: 1, state: 'failure' },
  { id: 2, attempt: 2, state: 'failure' },
  { id: 3, attempt: 3, state: 'success' },
];

function mountSwitcher(current: number) {
  return mount(AttemptSwitcher, {
    props: { current, attempts: runs } as never,
    global: {
      mocks: { $t: (key: string, params?: object) => `${key} ${JSON.stringify(params ?? {})}` },
      stubs: {
        DropdownMenu: { template: '<div><slot /></div>' },
        DropdownMenuTrigger: { template: '<div><slot /></div>' },
        DropdownMenuContent: { template: '<div><slot /></div>' },
        DropdownMenuItem: { template: '<div role="menuitem"><slot /></div>' },
        Icon: true,
        PipelineStatusIcon: true,
      },
    },
  });
}

describe('attemptSwitcher', () => {
  it('names the run out of the highest attempt', () => {
    expect(mountSwitcher(2).get('button').text()).toContain('{"attempt":2,"total":3}');
  });

  it('stays quiet on the latest run and warns on an older one', () => {
    expect(mountSwitcher(3).get('button').classes()).toContain('text-muted-foreground');
    expect(mountSwitcher(1).get('button').classes()).toContain('text-status-warning');
  });

  it('lists the newest run first and marks only that one as latest', () => {
    const items = mountSwitcher(1).findAll('[role="menuitem"]');
    expect(items.map((item) => item.attributes('data-attempt'))).toEqual(['3', '2', '1']);
    expect(items.filter((item) => item.text().includes('attempt_latest'))).toHaveLength(1);
    expect(items[0].text()).toContain('attempt_latest');
  });

  it('reports the picked run', async () => {
    const wrapper = mountSwitcher(3);
    await wrapper.findAll('[role="menuitem"]')[2].trigger('click');
    expect(wrapper.emitted('select')?.[0]).toEqual([runs[0]]);
  });
});
