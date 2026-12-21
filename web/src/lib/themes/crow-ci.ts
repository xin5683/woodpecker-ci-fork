import type { ThemeDefinition } from './types';

/**
 * Crow CI default theme
 *
 * Teal primary colors on cool slate (light) and gray (dark) neutrals, the same
 * palette as crowci.com. Teal sits apart from the status colors: failure red,
 * success green, warning amber and running blue.
 *
 * Light: Teal-700 primary (#0f766e) with white text, on slate neutrals (#f1f5f9 page, white
 * surfaces). It is dark enough for 4.5:1 text and for thin lines on white, so focus rings and
 * chart lines use the same color.
 * Dark: Teal-400 primary (#2dd4bf) with dark text, on gray neutrals (#111827 page, #1f2937 surfaces)
 */
export const crowCiTheme: ThemeDefinition = {
  id: 'crow-ci',
  name: 'Crow CI',
  description: 'Default Crow CI theme with teal accents',

  light: {
    // Backgrounds - slate-100 page with slate-900 text
    background: '#f1f5f9',
    foreground: '#0f172a',

    // Card - white surfaces on the slate page
    card: '#ffffff',
    cardForeground: '#0f172a',

    // Popover - same as card
    popover: '#ffffff',
    popoverForeground: '#0f172a',

    // Primary - teal-700 with white text
    primary: '#0f766e',
    primaryForeground: '#ffffff',

    // Secondary - slate-200
    secondary: '#e2e8f0',
    secondaryForeground: '#0f172a',

    // Muted - one step below the page so muted fills stay visible on it; text keeps 4.5:1 on accent
    muted: '#e9eef4',
    mutedForeground: '#5a687d',

    // Accent - neutral slate hover/active state
    accent: '#e2e8f0',
    accentForeground: '#0f172a',

    // Destructive - red-600
    destructive: '#dc2626',
    destructiveForeground: '#ffffff',

    // Borders - slate-200 hairlines, inputs and outline buttons slate-400 so controls stand out
    border: '#e2e8f0',
    input: '#94a3b8',
    ring: '#0f766e',

    // Charts - teal first, then the codefloe-tide accent palette
    chart1: '#0f766e',
    chart2: '#c96a00',
    chart3: '#2563eb',
    chart4: '#ca8a04',
    chart5: '#9333ea',

    // Sidebar - white, like the codefloe navbar
    sidebar: '#ffffff',
    sidebarForeground: '#0f172a',
    sidebarPrimary: '#0f766e',
    sidebarPrimaryForeground: '#ffffff',
    sidebarAccent: '#e2e8f0',
    sidebarAccentForeground: '#0f172a',
    sidebarBorder: '#e2e8f0',
    sidebarRing: '#0f766e',
  },

  dark: {
    // Backgrounds - gray-900 page with gray-50 text
    background: '#111827',
    foreground: '#f9fafb',

    // Card - gray-800 surfaces
    card: '#1f2937',
    cardForeground: '#f9fafb',

    // Popover - same as card
    popover: '#1f2937',
    popoverForeground: '#f9fafb',

    // Primary - teal-400 with gray-900 text
    primary: '#2dd4bf',
    primaryForeground: '#111827',

    // Secondary - gray-700
    secondary: '#374151',
    secondaryForeground: '#f9fafb',

    // Muted - codefloe box header, gray-400 text
    muted: '#273445',
    mutedForeground: '#9ca3af',

    // Accent - neutral gray hover/active state
    accent: '#374151',
    accentForeground: '#f9fafb',

    // Destructive - red-500, readable on the dark page
    destructive: '#ef4444',
    destructiveForeground: '#ffffff',

    // Borders - gray-700 hairlines; inputs stay gray-600 so controls stand out
    border: '#374151',
    input: '#4b5563',
    ring: '#2dd4bf',

    // Charts - teal first, then the codefloe-tide accent palette, lighter for dark mode
    chart1: '#2dd4bf',
    chart2: '#fb923c',
    chart3: '#3b82f6',
    chart4: '#eab308',
    chart5: '#a855f7',

    // Sidebar - gray-800, like the codefloe navbar
    sidebar: '#1f2937',
    sidebarForeground: '#f9fafb',
    sidebarPrimary: '#2dd4bf',
    sidebarPrimaryForeground: '#111827',
    sidebarAccent: '#374151',
    sidebarAccentForeground: '#f9fafb',
    sidebarBorder: '#374151',
    sidebarRing: '#2dd4bf',
  },
};
