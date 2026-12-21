import type { VariantProps } from 'class-variance-authority';
import { cva } from 'class-variance-authority';

export { default as Button } from './Button.vue';

// A disabled fill is neutral in every variant, so an inactive button never reads as a dimmed brand or danger colour.
const neutralWhenDisabled =
  'disabled:bg-muted disabled:text-muted-foreground disabled:opacity-100 disabled:shadow-none';

export const buttonVariants = cva(
  "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-md text-sm font-medium transition-all disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg:not([class*='size-'])]:size-4 shrink-0 [&_svg]:shrink-0 outline-none focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px] aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive",
  {
    variants: {
      variant: {
        default: `bg-primary text-primary-foreground shadow-xs hover:brightness-110 ${neutralWhenDisabled}`,
        // The final, confirmed step of a destructive action, in the footer of a dialog.
        destructive: `bg-destructive text-destructive-foreground shadow-xs hover:brightness-110 focus-visible:ring-destructive/20 dark:focus-visible:ring-destructive/40 ${neutralWhenDisabled}`,
        // Starts a destructive action from a page, a toolbar or a card; a dialog confirms it.
        'destructive-outline':
          'border border-destructive/60 bg-card text-status-failure shadow-xs hover:bg-destructive/10 hover:text-status-failure focus-visible:ring-destructive/20 dark:bg-input/30 dark:hover:bg-destructive/15 dark:focus-visible:ring-destructive/40',
        outline:
          'border border-input bg-card shadow-xs hover:bg-accent hover:text-accent-foreground dark:bg-input/30 dark:hover:bg-accent',
        secondary: `bg-secondary text-secondary-foreground shadow-xs hover:brightness-110 ${neutralWhenDisabled}`,
        ghost: 'hover:bg-accent hover:text-accent-foreground',
        link: 'text-primary underline-offset-4 hover:underline',
      },
      size: {
        default: 'h-9 px-4 py-2 has-[>svg]:px-3',
        sm: 'h-8 rounded-md gap-1.5 px-3 has-[>svg]:px-2.5',
        lg: 'h-10 rounded-md px-6 has-[>svg]:px-4',
        icon: 'size-9',
        'icon-sm': 'size-8',
        'icon-lg': 'size-10',
      },
    },
    defaultVariants: {
      variant: 'default',
      size: 'default',
    },
  },
);

export type ButtonVariants = VariantProps<typeof buttonVariants>;
