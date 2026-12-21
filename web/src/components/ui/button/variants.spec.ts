import { describe, expect, it } from 'vitest';

import { buttonVariants } from '.';

describe('button variants', () => {
  it.each(['default', 'destructive', 'secondary'] as const)('gives a disabled %s button a neutral fill', (variant) => {
    expect(buttonVariants({ variant })).toContain('disabled:bg-muted');
  });

  it('keeps the solid fill for confirmations and an outline for triggers', () => {
    expect(buttonVariants({ variant: 'destructive' })).toContain('bg-destructive');
    expect(buttonVariants({ variant: 'destructive-outline' })).not.toContain(' bg-destructive ');
    expect(buttonVariants({ variant: 'destructive-outline' })).toContain('border-destructive/60');
  });
});
