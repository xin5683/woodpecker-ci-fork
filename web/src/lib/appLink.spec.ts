import { describe, expect, it } from 'vitest';

import { isIOS, wrapAppLink } from './appLink';

describe('isIOS', () => {
  it.each([
    ['iPhone', 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)', 5, true],
    ['iPad with mobile sites', 'Mozilla/5.0 (iPad; CPU OS 18_0 like Mac OS X)', 5, true],
    ['iPad with desktop sites', 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', 5, true],
    ['Mac', 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', 0, false],
    ['Android', 'Mozilla/5.0 (Linux; Android 15; Pixel 9)', 5, false],
  ])('detects %s', (_, userAgent, maxTouchPoints, expected) => {
    expect(isIOS({ userAgent, maxTouchPoints })).toBe(expected);
  });
});

describe('wrapAppLink', () => {
  it('puts the whole link, with its log line, into the fragment', () => {
    expect(wrapAppLink('https://crowci.com/o/', 'https://ci.example.com/repos/7/pipeline/3/2#L14')).toBe(
      'https://crowci.com/o/#u=https%3A%2F%2Fci.example.com%2Frepos%2F7%2Fpipeline%2F3%2F2%23L14',
    );
  });

  it('keeps a single # when the base ends in one', () => {
    expect(wrapAppLink('https://crowci.com/o/#', 'https://a.b/')).toBe('https://crowci.com/o/#u=https%3A%2F%2Fa.b%2F');
  });
});
