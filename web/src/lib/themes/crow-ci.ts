import type { ThemeDefinition } from './types';

/**
 * Crow CI default theme, in the devXY brand language shared with crowci.com.
 *
 * Light: navy ink (#00172e) and navy primary buttons; white cards and a white sidebar on a pale
 * canvas (#f6f8fa), with cool hairline rules (#ccd6df) and a blue-grey inset (#e9eef3) for table
 * heads and code.
 * Dark: a deliberate navy, not an inverted white: a #00172e page, #062a4d surfaces and a sidebar
 * a step darker than the page, with light blue (#abcfe0) as the primary.
 *
 * Ember (#f24e24) is the `mark` colour, kept to small square marks. Failure red leans to crimson, at least 25 degrees of hue from ember,
 * so the two never read as the same signal, and running blue is more saturated than the light
 * blue primary in dark mode.
 *
 * Text is Manrope; buttons, tabs, group labels and table heads are Chakra Petch in sentence case,
 * and corners are square.
 */
export const crowCiTheme: ThemeDefinition = {
  id: 'crow-ci',
  name: 'Crow CI',
  description: 'Default Crow CI theme: navy ink, light blue and hairline rules',

  style: {
    fontSans:
      "'Manrope Variable', 'Manrope', -apple-system, BlinkMacSystemFont, 'Segoe UI', 'Helvetica Neue', Arial, 'Noto Sans', sans-serif, 'Apple Color Emoji', 'Segoe UI Emoji', 'Segoe UI Symbol', 'Noto Color Emoji'",
    fontLabel:
      "'Chakra Petch', 'Manrope Variable', 'Manrope', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif",
    labelCase: 'none',
    radius: '0px',
    // Manrope runs lighter than most UI faces at the same weight
    weightMedium: '600',
    weightSemibold: '700',
    marks: true,
  },

  light: {
    link: '#083766',
    statusFailure: '#b3134d',
    statusSuccess: '#17663f',
    statusWarning: '#8a4600',
    statusRunning: '#0b5fa5',
    statusNeutral: '#4a5d70',
    statusDeclined: '#6b21a8',
    mark: '#f24e24',

    // A pale canvas, so white cards and the white sidebar stand off it by a step
    background: '#f6f8fa',
    foreground: '#00172e',

    card: '#ffffff',
    cardForeground: '#00172e',

    popover: '#ffffff',
    popoverForeground: '#00172e',

    // Navy buttons with white text
    primary: '#00172e',
    primaryForeground: '#ffffff',

    secondary: '#e6eff5',
    secondaryForeground: '#00172e',

    // The inset of table heads, code and the sidebar; its text keeps 4.5:1 on it
    muted: '#e9eef3',
    mutedForeground: '#4a5d70',

    accent: '#e6eff5',
    accentForeground: '#00172e',

    destructive: '#b3134d',
    destructiveForeground: '#ffffff',

    // Hairlines inside the page; inputs and outline buttons reach 3:1 on white
    border: '#ccd6df',
    input: '#7d8fa0',
    ring: '#00172e',

    chart1: '#0b4f8a',
    chart2: '#c25a00',
    chart3: '#5b8fb0',
    chart4: '#9a7b00',
    chart5: '#7c3aed',

    sidebar: '#ffffff',
    sidebarForeground: '#00172e',
    sidebarPrimary: '#00172e',
    sidebarPrimaryForeground: '#ffffff',
    sidebarAccent: '#e6eff5',
    sidebarAccentForeground: '#00172e',
    sidebarBorder: '#ccd6df',
    sidebarRing: '#00172e',
  },

  dark: {
    link: '#cfe4ef',
    statusFailure: '#ff84a0',
    statusSuccess: '#7fd1a8',
    statusWarning: '#f5c35b',
    statusRunning: '#66b2ff',
    statusNeutral: '#a6b8c8',
    statusDeclined: '#d6b8ff',
    mark: '#f24e24',

    background: '#00172e',
    foreground: '#f4f6f8',

    card: '#062a4d',
    cardForeground: '#f4f6f8',

    popover: '#0a3258',
    popoverForeground: '#f4f6f8',

    // Light blue buttons with navy text
    primary: '#abcfe0',
    primaryForeground: '#00172e',

    secondary: '#0d3358',
    secondaryForeground: '#f4f6f8',

    muted: '#0d3358',
    mutedForeground: '#a6b8c8',

    accent: '#15406a',
    accentForeground: '#f4f6f8',

    destructive: '#ff84a0',
    destructiveForeground: '#00172e',

    border: '#24476b',
    input: '#6f8ba5',
    ring: '#abcfe0',

    chart1: '#abcfe0',
    chart2: '#ff9a4d',
    chart3: '#66b2ff',
    chart4: '#e8d06a',
    chart5: '#c4a3ff',

    // A step darker than the page, so sidebar and canvas do not merge
    sidebar: '#00101f',
    sidebarForeground: '#f4f6f8',
    sidebarPrimary: '#abcfe0',
    sidebarPrimaryForeground: '#00172e',
    sidebarAccent: '#0b2d4f',
    sidebarAccentForeground: '#f4f6f8',
    sidebarBorder: '#1d3d5e',
    sidebarRing: '#abcfe0',
  },
};
