import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import { createI18n } from 'vue-i18n';

import en from '~/assets/locales/en.json';

import MetricsHealthTile from './MetricsHealthTile.vue';

function mountTile(current?: number, previous?: number) {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  return mount(MetricsHealthTile, {
    props: { label: 'Pipelines', value: 10, current, previous },
    global: { plugins: [i18n], stubs: { Icon: true } },
  });
}

describe('metricsHealthTile', () => {
  it.each([
    [150, 100, 'Up 50% on the previous period'],
    [50, 100, 'Down 50% on the previous period'],
    [100, 100, 'Same as the previous period'],
    [100.2, 100, 'Same as the previous period'],
    [10, 0, 'No runs in the previous period'],
  ])('compares %s with %s', (current, previous, text) => {
    expect(mountTile(current, previous).text()).toContain(text);
  });

  it('says nothing about change without a previous period', () => {
    expect(mountTile(10).text()).not.toContain('previous period');
  });
});
