import { useColorMode, useStorage } from '@vueuse/core';
import { computed, watch } from 'vue';

import type { ThemeColorVariables, ThemeMode, ThemeOption, ThemeStyle } from '~/lib/themes';
import {
  CSS_VAR_MAP,
  DEFAULT_THEME_ID,
  getTheme,
  parseThemeOverrides,
  STYLE_VAR_MAP,
  THEME_OPTIONS,
} from '~/lib/themes';

// Color mode (light/dark/auto)
const {
  store: storeTheme,
  state: resolvedTheme,
  system: systemTheme,
} = useColorMode({
  storageKey: 'crow:theme',
});

// Migration: check for old single theme preference and migrate to new split keys
const OLD_THEME_KEY = 'crow:theme-name';
const LIGHT_THEME_KEY = 'crow:theme-name-light';
const DARK_THEME_KEY = 'crow:theme-name-dark';

function parseStoredValue(value: string | null): string | null {
  if (value === null) {
    return null;
  }
  // Try to parse as JSON (useStorage stores values JSON-encoded)
  try {
    return JSON.parse(value) as string;
  } catch {
    // If not valid JSON, return as-is (plain string)
    return value;
  }
}

function getInitialTheme(key: string): string {
  // Check if new key already exists
  const newValue = parseStoredValue(localStorage.getItem(key));
  if (newValue !== null) {
    return newValue;
  }
  // Migrate from old single theme key if it exists
  const oldValue = parseStoredValue(localStorage.getItem(OLD_THEME_KEY));
  if (oldValue !== null) {
    return oldValue;
  }
  return DEFAULT_THEME_ID;
}

// Separate theme names for light and dark modes
const lightThemeName = useStorage<string>(LIGHT_THEME_KEY, getInitialTheme(LIGHT_THEME_KEY));
const darkThemeName = useStorage<string>(DARK_THEME_KEY, getInitialTheme(DARK_THEME_KEY));

// Font size options
export const FONT_SIZE_OPTIONS = [
  { value: 12, label: '12px' },
  { value: 13, label: '13px' },
  { value: 14, label: '14px (Default)' },
  { value: 15, label: '15px' },
  { value: 16, label: '16px' },
] as const;

// Base font size (default: 14px)
const fontSize = useStorage<number>('crow:font-size', 14);

// Current theme definition (computed from mode-specific theme name)
const currentTheme = computed(() => {
  const mode = resolvedTheme.value;
  const themeName = mode === 'light' ? lightThemeName.value : darkThemeName.value;
  return getTheme(themeName);
});

// User-provided CSS overriding individual theme variables (empty = no overrides)
const themeOverridesCss = useStorage<string>('crow:theme-overrides', '');

const themeOverrides = computed(() => parseThemeOverrides(themeOverridesCss.value).overrides);

// Available themes for UI
const availableThemes = computed<ThemeOption[]>(() => THEME_OPTIONS);

/**
 * Colors of the theme selected for a mode, with the user's overrides on top
 */
function themeColorsFor(mode: ThemeMode): ThemeColorVariables {
  const theme = getTheme(mode === 'light' ? lightThemeName.value : darkThemeName.value);
  return { ...theme[mode], ...themeOverrides.value[mode] };
}

/**
 * CSS custom properties for a mode's colors, to scope a subtree to that mode
 */
function themeVariablesFor(mode: ThemeMode): Record<string, string> {
  const colors = themeColorsFor(mode);
  const vars: Record<string, string> = {};
  for (const [key, cssVar] of Object.entries(CSS_VAR_MAP)) {
    const value = colors[key as keyof ThemeColorVariables];
    if (value !== undefined && value !== '') {
      vars[cssVar] = value;
    }
  }
  return vars;
}

/**
 * Apply theme CSS variables to document root
 */
function applyThemeVariables(colors: ThemeColorVariables) {
  const root = document.documentElement;
  for (const [key, cssVar] of Object.entries(CSS_VAR_MAP)) {
    const value = colors[key as keyof ThemeColorVariables];
    if (value !== undefined && value !== '') {
      root.style.setProperty(cssVar, value);
    }
  }
}

/**
 * Apply a theme's typography and shape, falling back to the stylesheet's defaults for unset fields
 */
function applyThemeStyle(style: ThemeStyle | undefined) {
  const root = document.documentElement;
  for (const [key, cssVar] of Object.entries(STYLE_VAR_MAP)) {
    const raw = style?.[key as keyof ThemeStyle];
    const value = typeof raw === 'boolean' ? (raw ? 'inline-block' : 'none') : raw;
    if (value !== undefined && value !== '') {
      root.style.setProperty(cssVar, value);
    } else {
      root.style.removeProperty(cssVar);
    }
  }
}

/**
 * Apply font size to document root
 */
function applyFontSize(size: number) {
  document.documentElement.style.setProperty('font-size', `${size}px`);
}

/**
 * Update theme classes, attributes, and CSS variables
 */
function updateTheme() {
  const mode = resolvedTheme.value;

  // Update document classes and data-theme attribute
  if (mode === 'dark') {
    document.documentElement.classList.remove('light');
    document.documentElement.classList.add('dark');
    document.documentElement.setAttribute('data-theme', 'dark');
  } else {
    document.documentElement.classList.remove('dark');
    document.documentElement.classList.add('light');
    document.documentElement.setAttribute('data-theme', 'light');
  }

  // Apply theme-specific CSS variables, with the user's overrides on top
  const colors = themeColorsFor(mode);
  applyThemeVariables(colors);
  applyThemeStyle(currentTheme.value.style);
  document.querySelector('meta[name=theme-color]')?.setAttribute('content', colors.background);

  // Apply font size
  applyFontSize(fontSize.value);
}

// Watch for theme or mode changes
watch([storeTheme, systemTheme, lightThemeName, darkThemeName, themeOverrides], updateTheme, { immediate: true });

// Watch for font size changes
watch(fontSize, applyFontSize, { immediate: true });

/**
 * Theme composable for managing color scheme and theme selection
 */
export function useTheme() {
  return {
    /** Resolved theme mode ('light' | 'dark') */
    theme: resolvedTheme,

    /** Stored theme mode preference ('light' | 'dark' | 'auto') */
    storeTheme,

    /** Selected theme name for light mode */
    lightThemeName,

    /** Selected theme name for dark mode */
    darkThemeName,

    /** Currently active theme definition */
    currentTheme,

    /** User-provided CSS overriding variables of the selected themes */
    themeOverridesCss,

    /** Available themes for UI selection */
    availableThemes,

    /** Base font size in pixels */
    fontSize,

    /** CSS custom properties of the theme selected for a mode, for a subtree shown in that mode */
    themeVariablesFor,
  };
}
