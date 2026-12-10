'use client';

import { cn } from '@/lib/cn';

export interface OptionCard {
  value: string;
  title: string;
  /** A spec — layer height, a temperature. Rendered in mono. */
  meta?: string;
  body: string;
  detail?: string;
}

export interface OptionCardsProps {
  /** Radio group name. Also the id prefix for each input. */
  name: string;
  legend: string;
  hint?: string;
  options: readonly OptionCard[];
  value: string;
  onChange: (value: string) => void;
  className?: string;
}

/**
 * A radio group that looks like cards. Real `<input type="radio">` elements
 * inside real `<label>`s, visually hidden but focusable, so arrow keys and
 * screen readers behave the way they do in any other form.
 */
export function OptionCards({
  name,
  legend,
  hint,
  options,
  value,
  onChange,
  className,
}: OptionCardsProps) {
  const hintId = hint ? `${name}-hint` : undefined;

  return (
    <fieldset>
      <legend className="font-mono text-2xs font-bold uppercase tracking-[0.1em] text-muted">
        {legend}
      </legend>
      {hint ? (
        <p id={hintId} className="mt-2 text-xs text-muted">
          {hint}
        </p>
      ) : null}
      <div className={cn('mt-3 grid gap-3 sm:grid-cols-2', className)}>
        {options.map((option) => {
          const selected = option.value === value;
          return (
            <label key={option.value} htmlFor={`${name}-${option.value}`} className="block cursor-pointer">
              <input
                type="radio"
                id={`${name}-${option.value}`}
                name={name}
                value={option.value}
                checked={selected}
                onChange={() => onChange(option.value)}
                className="peer sr-only"
              />
              <span
                className={cn(
                  'flex min-h-tap w-full flex-col gap-1 rounded border p-4 transition-[border-color,background-color]',
                  'peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-accent',
                  selected
                    ? 'border-accent bg-panel-2'
                    : 'border-line-2 bg-panel hover:border-line-2 hover:bg-panel-2',
                )}
              >
                <span className="flex items-baseline justify-between gap-3">
                  <span
                    className={cn(
                      'font-mono text-sm font-bold uppercase tracking-[0.08em]',
                      selected ? 'text-accent' : 'text-bone',
                    )}
                  >
                    {option.title}
                  </span>
                  {option.meta ? (
                    <span className="font-mono text-2xs uppercase text-dim">{option.meta}</span>
                  ) : null}
                </span>
                <span className="text-sm text-muted">{option.body}</span>
                {option.detail ? (
                  <span className="text-xs leading-relaxed text-dim">{option.detail}</span>
                ) : null}
              </span>
            </label>
          );
        })}
      </div>
    </fieldset>
  );
}
