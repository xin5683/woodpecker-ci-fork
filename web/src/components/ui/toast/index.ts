import type { VariantProps } from 'class-variance-authority';
import { cva } from 'class-variance-authority';

export { default as ToastAlert } from './ToastAlert.vue';

export const toastAlertVariants = cva(
  'relative rounded-lg border text-sm grid grid-cols-[16px_1fr] gap-y-0.5 items-center',
  {
    variants: {
      variant: {
        default: 'bg-background text-foreground border-border',
        success: 'bg-background text-foreground border-border [&>svg]:text-status-success',
        error: 'bg-background text-destructive border-destructive [&>svg]:text-destructive',
        warning: 'bg-background text-foreground border-border [&>svg]:text-status-warning',
        info: 'bg-background text-foreground border-border [&>svg]:text-status-running',
      },
      compact: {
        true: 'px-3 py-2 gap-x-2',
        false: 'w-full px-4 py-3 gap-x-3',
      },
    },
    defaultVariants: {
      variant: 'default',
      compact: false,
    },
  },
);

export type ToastAlertVariants = VariantProps<typeof toastAlertVariants>;

export const toastIcons = {
  success: 'ph:check-circle',
  error: 'ph:x-circle',
  warning: 'ph:warning',
  info: 'ph:info',
  default: 'ph:info',
} as const;

export type ToastVariant = 'default' | 'success' | 'error' | 'warning' | 'info';

export interface ToastAction {
  label: string;
  onClick: () => void;
}
