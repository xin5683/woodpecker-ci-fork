import { describe, expect, it } from 'vitest';
import { THEMES } from './index';
import { mergeCustomThemes } from './custom';
import { parseThemeOverrides } from './overrides';

const HEX_REGEX = /^#([\da-f]{2})([\da-f]{2})([\da-f]{2})$/i;
const OKLCH_REGEX = /^oklch\(\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)/;
// Below this a colour reads as grey, so it has no hue to confuse with failure red.
const NEUTRAL_CHROMA = 0.04;
const MIN_TEXT_CONTRAST = 4.5;
const MIN_HUE_SEPARATION = 25;
// Doom 64's brand is red, so its primary stays apart from failure by lightness alone.
const RED_BRAND_THEMES = new Set(['doom-64']);

type Oklab = [lightness: number, a: number, b: number];

function hexToOklab(hex: string): Oklab {
  const channels = HEX_REGEX.exec(hex)!.slice(1);
  const [r, g, b] = channels.map((channel) => {
    const value = Number.parseInt(channel, 16) / 255;
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  });
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

function toOklab(color: string): Oklab {
  const oklch = OKLCH_REGEX.exec(color);
  if (!oklch) return hexToOklab(color);
  const [lightness, chroma, hue] = oklch.slice(1).map(Number);
  const radians = (hue * Math.PI) / 180;
  return [lightness, chroma * Math.cos(radians), chroma * Math.sin(radians)];
}

function chroma([, a, b]: Oklab): number {
  return Math.hypot(a, b);
}

function hueDistance(first: Oklab, second: Oklab): number {
  const degrees = ([, a, b]: Oklab) => (Math.atan2(b, a) * 180) / Math.PI;
  const distance = Math.abs(degrees(first) - degrees(second)) % 360;
  return distance > 180 ? 360 - distance : distance;
}

function relativeLuminance([lightness, a, b]: Oklab): number {
  const l = (lightness + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (lightness - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (lightness - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const clamp = (value: number) => Math.min(1, Math.max(0, value));
  return (
    0.2126 * clamp(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s) +
    0.7152 * clamp(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s) +
    0.0722 * clamp(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s)
  );
}

function contrast(first: string, second: string): number {
  const [lighter, darker] = [first, second].map((color) => relativeLuminance(toOklab(color))).toSorted((a, b) => b - a);
  return (lighter + 0.05) / (darker + 0.05);
}

describe('primary colour', () => {
  it.each(THEMES)('keeps its text readable in $id', (theme) => {
    for (const colors of [theme.light, theme.dark]) {
      expect(contrast(colors.primary, colors.primaryForeground)).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    }
  });

  it.each(THEMES.filter((theme) => !RED_BRAND_THEMES.has(theme.id)))(
    'stays apart from failure red in the light mode of $id',
    (theme) => {
      const primary = toOklab(theme.light.primary);
      if (chroma(primary) < NEUTRAL_CHROMA) return;
      expect(hueDistance(primary, toOklab(theme.light.statusFailure!))).toBeGreaterThanOrEqual(MIN_HUE_SEPARATION);
    },
  );
});

describe('brand mark', () => {
  // A mark of its own colour sits beside labels, so it must never read as a failure.
  it.each(THEMES.filter((theme) => theme.light.mark !== theme.light.primary))(
    'stays apart from failure red in $id',
    (theme) => {
      for (const colors of [theme.light, theme.dark]) {
        expect(hueDistance(toOklab(colors.mark!), toOklab(colors.statusFailure!))).toBeGreaterThanOrEqual(
          MIN_HUE_SEPARATION,
        );
      }
    },
  );
});

describe('semantic colour roles', () => {
  it.each(THEMES)('keeps brand, navigation, and status separate in $id', (theme) => {
    for (const colors of [theme.light, theme.dark]) {
      expect(colors.link).toBeTruthy();
      expect(colors.statusFailure).toBeTruthy();
      expect(colors.statusRunning).not.toBe(colors.primary);
      expect(colors.statusWarning).not.toBe(colors.primary);
      expect(colors.link).not.toBe(colors.primary);
    }
  });
  it('inherits roles for older custom themes and accepts explicit role overrides', () => {
    const themes = mergeCustomThemes(
      THEMES,
      [{ id: 'custom', light: { primary: '#a65300', link: '#123456' } }],
      'crow-ci',
      () => true,
    );
    const theme = themes.at(-1)!;
    expect(theme.light.link).toBe('#123456');
    expect(theme.dark.statusFailure).toBe(THEMES[0].dark.statusFailure);
    expect(
      parseThemeOverrides(':root { --status-warning: #654321; --link: #123456; }', () => true).overrides.light,
    ).toEqual({ statusWarning: '#654321', link: '#123456' });
  });
});
