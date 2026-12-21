import { describe, expect, it } from 'vitest';
import { nextTick } from 'vue';

import { useTheme } from './useTheme';
import { modernMinimalTheme } from '~/lib/themes/modern-minimal';

describe('themeVariablesFor', () => {
  it('returns the palette of the theme selected for the requested mode, not the active one', async () => {
    const { storeTheme, lightThemeName, darkThemeName, themeOverridesCss, themeVariablesFor } = useTheme();
    storeTheme.value = 'light';
    lightThemeName.value = 'modern-minimal';
    darkThemeName.value = 'modern-minimal';
    themeOverridesCss.value = '';
    await nextTick();

    const vars = themeVariablesFor('dark');

    expect(vars['--card']).toBe(modernMinimalTheme.dark.card);
    expect(vars['--foreground']).toBe(modernMinimalTheme.dark.foreground);
    expect(document.documentElement.style.getPropertyValue('--card')).toBe(modernMinimalTheme.light.card);
  });

  it('applies the user overrides of that mode', () => {
    const { themeOverridesCss, themeVariablesFor } = useTheme();
    themeOverridesCss.value = '.dark { --card: #101010; }';

    expect(themeVariablesFor('dark')['--card']).toBe('#101010');
    expect(themeVariablesFor('light')['--card']).toBe(modernMinimalTheme.light.card);
  });
});
