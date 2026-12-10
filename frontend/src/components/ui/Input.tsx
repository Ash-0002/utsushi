import type { InputHTMLAttributes } from 'react';
import { cn } from '@/lib/cn';

export interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  id: string;
  label: string;
  hint?: string;
  error?: string;
  /** Hide the label visually but keep it for screen readers. */
  labelHidden?: boolean;
}

const field =
  'min-h-tap w-full rounded border bg-panel px-3 py-2 font-mono text-sm text-bone placeholder:text-dim focus:outline-none focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent';

export function Input({
  id,
  label,
  hint,
  error,
  labelHidden = false,
  className,
  ...rest
}: InputProps) {
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  const describedBy = [hintId, errorId].filter(Boolean).join(' ') || undefined;

  return (
    <div className="flex flex-col gap-2">
      <label
        htmlFor={id}
        className={cn(
          'font-mono text-2xs font-bold uppercase text-muted',
          labelHidden && 'sr-only',
        )}
      >
        {label}
      </label>
      <input
        id={id}
        className={cn(field, error ? 'border-second' : 'border-line-2', className)}
        aria-describedby={describedBy}
        aria-invalid={error ? true : undefined}
        {...rest}
      />
      {hint ? (
        <p id={hintId} className="text-xs text-muted">
          {hint}
        </p>
      ) : null}
      {error ? (
        <p id={errorId} className="font-mono text-xs text-second">
          {error}
        </p>
      ) : null}
    </div>
  );
}
