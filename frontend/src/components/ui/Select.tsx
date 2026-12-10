import type { SelectHTMLAttributes } from 'react';
import { cn } from '@/lib/cn';

export interface SelectOption {
  value: string;
  label: string;
}

export interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
  id: string;
  label: string;
  options: readonly SelectOption[];
  labelHidden?: boolean;
}

export function Select({
  id,
  label,
  options,
  labelHidden = false,
  className,
  ...rest
}: SelectProps) {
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
      <select
        id={id}
        className={cn(
          'min-h-tap w-full rounded border border-line-2 bg-panel px-3 py-2 font-mono text-sm text-bone',
          className,
        )}
        {...rest}
      >
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    </div>
  );
}
