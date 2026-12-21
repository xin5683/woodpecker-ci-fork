import { mount } from '@vue/test-utils';
import type { PipelineStatus } from '~/lib/api/types';
import { describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';
import PipelineStatusIcon from './PipelineStatusIcon.vue';

// Mock vue-i18n
vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}));

// Mock useTheme
vi.mock('~/compositions/useTheme', () => ({
  useTheme: () => ({
    theme: ref('light'),
    storeTheme: ref('auto'),
    themeName: ref('crow-ci'),
    currentTheme: ref({ id: 'crow-ci', name: 'Crow CI', light: {}, dark: {} }),
    availableThemes: ref([]),
  }),
}));

describe('pipelineStatusIcon', () => {
  describe('status to color mapping', () => {
    const statusColorTests: Array<{ status: PipelineStatus; expectedClass: string }> = [
      { status: 'success', expectedClass: 'text-status-success' },
      { status: 'failure', expectedClass: 'text-status-failure' },
      { status: 'error', expectedClass: 'text-status-failure' },
      { status: 'declined', expectedClass: 'text-muted-foreground' },
      { status: 'blocked', expectedClass: 'text-status-warning' },
      { status: 'pending', expectedClass: 'text-muted-foreground' },
    ];

    statusColorTests.forEach(({ status, expectedClass }) => {
      it(`applies ${expectedClass} for ${status} status`, () => {
        const wrapper = mount(PipelineStatusIcon, {
          props: { status },
        });

        const icon = wrapper.findComponent({ name: 'Icon' });
        expect(icon.exists()).toBe(true);
        expect(icon.classes()).toContain(expectedClass);
      });
    });
  });

  describe('cancelled status', () => {
    it('renders the slashed circle in the neutral status colour', () => {
      const wrapper = mount(PipelineStatusIcon, {
        props: { status: 'killed' as PipelineStatus },
      });

      const icon = wrapper.find('svg');
      expect(icon.classes()).toContain('text-muted-foreground');
      expect(icon.find('path').exists()).toBe(true);
    });
  });

  describe('active statuses', () => {
    it('shows spinner for preparing status', () => {
      const wrapper = mount(PipelineStatusIcon, {
        props: { status: 'preparing' as PipelineStatus },
      });

      const spinner = wrapper.findComponent({ name: 'Icon' });
      expect(spinner.exists()).toBe(true);
      expect(spinner.props('name')).toBe('spinner');
      expect(spinner.element.parentElement?.classList.contains('text-status-running')).toBe(true);
    });

    it('shows spinner for running status', () => {
      const wrapper = mount(PipelineStatusIcon, {
        props: { status: 'running' as PipelineStatus },
      });

      // Should show spinner instead of status icon
      const spinner = wrapper.findComponent({ name: 'Icon' });
      expect(spinner.exists()).toBe(true);
      expect(spinner.props('name')).toBe('spinner');

      expect(spinner.element.parentElement?.classList.contains('text-status-running')).toBe(true);
    });

    it('shows spinner for started status', () => {
      const wrapper = mount(PipelineStatusIcon, {
        props: { status: 'started' as PipelineStatus },
      });

      const spinner = wrapper.findComponent({ name: 'Icon' });
      expect(spinner.exists()).toBe(true);
      expect(spinner.props('name')).toBe('spinner');

      // The direct child should be a div containing the spinner, not a status icon
      const statusIcon = wrapper.find('[class*="status-started"]');
      expect(statusIcon.exists()).toBe(false);
    });
  });

  describe('service indicator', () => {
    it('shows service icon when service prop is true', () => {
      const wrapper = mount(PipelineStatusIcon, {
        props: {
          status: 'running' as PipelineStatus,
          service: true,
        },
      });

      // Should show icon instead of spinner when service is true
      const icon = wrapper.findComponent({ name: 'Icon' });
      expect(icon.exists()).toBe(true);
      expect(icon.props('name')).toBe('mdi-wind-power-outline');
    });

    it('shows service icon for any status when service is true', () => {
      const wrapper = mount(PipelineStatusIcon, {
        props: {
          status: 'success' as PipelineStatus,
          service: true,
        },
      });

      const icon = wrapper.findComponent({ name: 'Icon' });
      expect(icon.props('name')).toBe('mdi-wind-power-outline');
    });
  });

  describe('skipped status', () => {
    it('uses the glyph of the pipeline graph', () => {
      const wrapper = mount(PipelineStatusIcon, { props: { status: 'skipped' } });

      expect(wrapper.findComponent({ name: 'PipelineGraphStateIcon' }).props('state')).toBe('skipped');
      expect(wrapper.findComponent({ name: 'Icon' }).exists()).toBe(false);
    });
  });

  describe('status icon names', () => {
    const statusIconTests: Array<{ status: PipelineStatus; expectedIconName: string }> = [
      { status: 'success', expectedIconName: 'status-success' },
      { status: 'failure', expectedIconName: 'ph:x-circle' },
      { status: 'error', expectedIconName: 'ph:x-circle' },
      { status: 'pending', expectedIconName: 'status-pending' },
      { status: 'blocked', expectedIconName: 'pause' },
      { status: 'declined', expectedIconName: 'ph:x-circle' },
    ];

    statusIconTests.forEach(({ status, expectedIconName }) => {
      it(`uses ${expectedIconName} icon for ${status} status`, () => {
        const wrapper = mount(PipelineStatusIcon, {
          props: { status },
        });

        const icon = wrapper.findComponent({ name: 'Icon' });
        expect(icon.props('name')).toBe(expectedIconName);
      });
    });
  });

  describe('failure glyph', () => {
    it.each(['failure', 'error'] as PipelineStatus[])('fills the %s glyph', (status) => {
      const icon = mount(PipelineStatusIcon, { props: { status } }).findComponent({ name: 'Icon' });
      expect(icon.vm.$attrs.weight).toBe('fill');
    });

    it('keeps declined as an outline, so only a failure is solid', () => {
      const icon = mount(PipelineStatusIcon, { props: { status: 'declined' } }).findComponent({ name: 'Icon' });
      expect(icon.vm.$attrs.weight).toBeUndefined();
    });
  });

  describe('title attribute', () => {
    it('uses custom title when provided', () => {
      const wrapper = mount(PipelineStatusIcon, {
        props: {
          status: 'success' as PipelineStatus,
          title: 'Custom title',
        },
      });

      const container = wrapper.find('div');
      expect(container.attributes('title')).toBe('Custom title');
    });

    it('uses default status description when no custom title', () => {
      const wrapper = mount(PipelineStatusIcon, {
        props: {
          status: 'success' as PipelineStatus,
        },
      });

      const container = wrapper.find('div');
      // Should contain the i18n key pattern
      expect(container.attributes('title')).toContain('repo.pipeline.status.status');
    });
  });

  describe('icon size', () => {
    it('sets icon size to 1.5rem', () => {
      const wrapper = mount(PipelineStatusIcon, {
        props: { status: 'success' as PipelineStatus },
      });

      const icon = wrapper.findComponent({ name: 'Icon' });
      expect(icon.props('size')).toBe('1.5rem');
    });
  });
});
