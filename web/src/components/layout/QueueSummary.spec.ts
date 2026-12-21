import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';

import QueueSummary from './QueueSummary.vue';

const active = ref<{ status: string }[]>([]);
const approvals = ref<unknown[]>([]);
const toggle = vi.fn();

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string, values?: { count: number }) => (values ? `${key}:${values.count}` : key) }),
}));
vi.mock('~/compositions/usePipelineFeed', () => ({
  default: () => ({
    activePipelines: active,
    pendingWorkflowApprovals: approvals,
    toggle,
    isOpen: ref(false),
    load: vi.fn(),
  }),
}));

const passthrough = defineComponent({
  setup:
    (_, { slots, attrs }) =>
    () =>
      h('div', attrs, slots.default?.()),
});

function mountSummary() {
  return mount(QueueSummary, {
    global: {
      mocks: { $t: (key: string) => key },
      stubs: {
        Icon: true,
        Spinner: true,
        SidebarGroup: passthrough,
        SidebarGroupLabel: passthrough,
        SidebarMenu: passthrough,
        SidebarMenuItem: passthrough,
        SidebarMenuButton: defineComponent({
          emits: ['click'],
          setup:
            (_, { slots, attrs, emit }) =>
            () =>
              h('button', { ...attrs, onClick: () => emit('click') }, slots.default?.()),
        }),
      },
    },
  });
}

describe('queue summary', () => {
  it('says what each count means and opens the queue from any of them', async () => {
    active.value = [{ status: 'running' }, { status: 'started' }, { status: 'pending' }, { status: 'blocked' }];
    approvals.value = [{}];
    const wrapper = mountSummary();

    expect(wrapper.find('[data-testid="queue-running"]').text()).toBe('nav_queue_running:2');
    expect(wrapper.find('[data-testid="queue-pending"]').text()).toBe('nav_queue_pending:1');
    expect(wrapper.find('[data-testid="queue-approval"]').text()).toBe('nav_queue_approval:2');

    await wrapper.find('[data-testid="queue-pending"]').trigger('click');
    expect(toggle).toHaveBeenCalledOnce();
  });

  it('says an empty queue is empty and still offers the recent runs', async () => {
    active.value = [];
    approvals.value = [];
    toggle.mockClear();
    const wrapper = mountSummary();

    expect(wrapper.findAll('button')).toHaveLength(1);
    expect(wrapper.find('[data-testid="queue-empty"]').element.tagName).toBe('LI');
    expect(wrapper.find('[data-testid="queue-empty"]').text()).toBe('nav_queue_empty');
    expect(wrapper.find('[data-testid="queue-history"]').text()).toBe('nav_queue_history');

    await wrapper.find('[data-testid="queue-history"]').trigger('click');
    expect(toggle).toHaveBeenCalledOnce();
  });

  it('drops the recent runs line while a count already opens the panel', () => {
    active.value = [{ status: 'running' }];
    approvals.value = [];
    const wrapper = mountSummary();

    expect(wrapper.find('[data-testid="queue-empty"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="queue-history"]').exists()).toBe(false);
    expect(wrapper.findAll('button')).toHaveLength(1);
  });
});
