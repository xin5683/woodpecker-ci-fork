import { describe, expect, it } from 'vitest';

import { badgeVariants } from '.';

describe('badge variants', () => {
  it.each([undefined, 'default', 'secondary', 'outline'] as const)(
    'never fills a %s badge with the brand color',
    (variant) => {
      expect(badgeVariants({ variant })).not.toMatch(/bg-primary/);
    },
  );

  it.each(['success', 'warning', 'running', 'neutral', 'declined', 'failure'] as const)(
    'draws the %s state from its status token',
    (variant) => {
      expect(badgeVariants({ variant })).toContain(`text-status-${variant}`);
    },
  );
});
