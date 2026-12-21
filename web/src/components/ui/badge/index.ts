import type { VariantProps } from 'class-variance-authority';
import { cva } from 'class-variance-authority';

export { default as Badge } from './Badge.vue';

const neutral = 'border-transparent bg-secondary text-secondary-foreground [a&]:hover:bg-secondary/90';

const status = {
  failure: 'border-status-failure/40 bg-status-failure/10 text-status-failure',
  success: 'border-status-success/40 bg-status-success/10 text-status-success',
  warning: 'border-status-warning/40 bg-status-warning/10 text-status-warning',
  running: 'border-status-running/40 bg-status-running/10 text-status-running',
  neutral: 'border-status-neutral/40 bg-status-neutral/10 text-status-neutral',
  declined: 'border-status-declined/40 bg-status-declined/10 text-status-declined',
};

export const badgeVariants = cva(
  'inline-flex items-center justify-center rounded-md border px-2 py-0.5 text-xs font-medium w-fit whitespace-nowrap shrink-0 [&>svg]:size-3 gap-1 [&>svg]:pointer-events-none focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px] aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive transition-[color,box-shadow] overflow-hidden',
  {
    variants: {
      // Default and secondary label things. A state always takes the variant of its status
      // token, so the brand color never stands for a state.
      variant: {
        default: neutral,
        secondary: neutral,
        destructive: status.failure,
        failure: status.failure,
        success: status.success,
        warning: status.warning,
        running: status.running,
        neutral: status.neutral,
        declined: status.declined,
        outline:
          'text-foreground border-gray-300 dark:border-gray-600 [a&]:hover:bg-accent [a&]:hover:text-accent-foreground',
      },
    },
    defaultVariants: {
      variant: 'default',
    },
  },
);
export type BadgeVariants = VariantProps<typeof badgeVariants>;
