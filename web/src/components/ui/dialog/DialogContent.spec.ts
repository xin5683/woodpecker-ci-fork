import { mount } from '@vue/test-utils';
import { afterEach, describe, expect, it } from 'vitest';
import { defineComponent } from 'vue';

import { Dialog, DialogContent, DialogDescription, DialogTitle } from '~/components/ui/dialog';

const Host = defineComponent({
  components: { Dialog, DialogContent, DialogDescription, DialogTitle },
  template: `
    <Dialog :open="true">
      <DialogContent>
        <DialogTitle>Title</DialogTitle>
        <DialogDescription>Description</DialogDescription>
      </DialogContent>
    </Dialog>
  `,
});

describe('dialogContent', () => {
  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('names the corner button Close, apart from any Cancel in the dialog', async () => {
    const wrapper = mount(Host, { attachTo: document.body });
    await wrapper.vm.$nextTick();
    await new Promise((resolve) => setTimeout(resolve));
    const close = [...document.querySelectorAll('[data-slot="dialog-content"] button')].at(-1);
    expect(close?.textContent?.trim()).toBe('close');
    expect(close?.className).toContain('size-[32px]');
    expect(document.querySelector('[role=dialog]')?.getAttribute('aria-modal')).toBe('true');
    wrapper.unmount();
  });
});
