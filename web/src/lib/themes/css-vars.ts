import type { ThemeColorVariables, ThemeStyle } from './types';

/**
 * Maps ThemeColorVariables keys to CSS custom property names
 */
export const SEMANTIC_VAR_MAP = {
  link: '--link',
  statusFailure: '--status-failure',
  statusSuccess: '--status-success',
  statusWarning: '--status-warning',
  statusRunning: '--status-running',
  statusNeutral: '--status-neutral',
  statusDeclined: '--status-declined',
  mark: '--mark',
} as const;

/** Maps ThemeStyle keys to CSS custom property names */
export const STYLE_VAR_MAP: Record<keyof ThemeStyle, string> = {
  fontSans: '--font-sans',
  fontLabel: '--font-label',
  labelCase: '--label-case',
  labelTracking: '--label-tracking',
  radius: '--radius',
  weightMedium: '--font-weight-medium',
  weightSemibold: '--font-weight-semibold',
  marks: '--mark-display',
};

export const CSS_VAR_MAP: Record<keyof ThemeColorVariables, string> = {
  ...SEMANTIC_VAR_MAP,
  background: '--background',
  foreground: '--foreground',
  card: '--card',
  cardForeground: '--card-foreground',
  popover: '--popover',
  popoverForeground: '--popover-foreground',
  primary: '--primary',
  primaryForeground: '--primary-foreground',
  secondary: '--secondary',
  secondaryForeground: '--secondary-foreground',
  muted: '--muted',
  mutedForeground: '--muted-foreground',
  accent: '--accent',
  accentForeground: '--accent-foreground',
  destructive: '--destructive',
  destructiveForeground: '--destructive-foreground',
  border: '--border',
  input: '--input',
  ring: '--ring',
  chart1: '--chart-1',
  chart2: '--chart-2',
  chart3: '--chart-3',
  chart4: '--chart-4',
  chart5: '--chart-5',
  sidebar: '--sidebar',
  sidebarForeground: '--sidebar-foreground',
  sidebarPrimary: '--sidebar-primary',
  sidebarPrimaryForeground: '--sidebar-primary-foreground',
  sidebarAccent: '--sidebar-accent',
  sidebarAccentForeground: '--sidebar-accent-foreground',
  sidebarBorder: '--sidebar-border',
  sidebarRing: '--sidebar-ring',
};

/** Reverse lookup from CSS custom property name to ThemeColorVariables key */
export const CSS_VAR_KEYS = new Map<string, keyof ThemeColorVariables>(
  Object.entries(CSS_VAR_MAP).map(([key, cssVar]) => [cssVar, key as keyof ThemeColorVariables]),
);
