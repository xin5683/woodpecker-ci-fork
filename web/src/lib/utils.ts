import type { ClassValue } from 'clsx';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

// Every toolbar control has the same solid outline. A filter with a value set adds the primary tint.
export function filterButtonClass(active: boolean): string {
  return active ? 'h-8 border-primary bg-primary/10 dark:bg-primary/15' : 'h-8';
}
