import type { ButtonHTMLAttributes } from 'react';
import { cn } from '@/lib/cn';

export type ButtonVariant = 'primary' | 'ghost' | 'quiet';
export type ButtonSize = 'md' | 'lg';

const base =
  'inline-flex items-center justify-center gap-2 rounded font-mono text-xs font-bold uppercase tracking-[0.1em] transition-[transform,background-color,border-color,color] disabled:cursor-not-allowed disabled:opacity-40';

const variants: Record<ButtonVariant, string> = {
  primary: 'bg-accent text-accent-ink hover:brightness-110 active:translate-y-px',
  ghost: 'border border-line-2 text-bone hover:border-accent hover:text-accent',
  quiet: 'text-muted hover:text-bone',
};

const sizes: Record<ButtonSize, string> = {
  md: 'min-h-tap h-[46px] px-5',
  lg: 'h-[56px] px-7 text-sm',
};

/** Class names for a link that has to look like a button. */
export function buttonClasses(variant: ButtonVariant = 'primary', size: ButtonSize = 'md'): string {
  return cn(base, variants[variant], sizes[size]);
}

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  block?: boolean;
}

export function Button({
  variant = 'primary',
  size = 'md',
  block = false,
  className,
  type = 'button',
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type}
      className={cn(buttonClasses(variant, size), block && 'w-full', className)}
      {...rest}
    />
  );
}
