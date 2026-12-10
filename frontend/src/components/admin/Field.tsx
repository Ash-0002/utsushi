/**
 * Form controls the shared ui/ barrel does not carry yet: a textarea, a
 * checkbox and the money field. They follow Input.tsx exactly — the control
 * owns its own <label>, hint and error, and the label is always real.
 */

'use client';

import type { ChangeEvent, ReactNode, TextareaHTMLAttributes } from 'react';
import { cn } from '@/lib/cn';
import { formatPaise } from '@/lib/money';
import { Input } from '@/components/ui';

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  id: string;
  label: string;
  hint?: string;
  error?: string;
}

export function Textarea({ id, label, hint, error, className, ...rest }: TextareaProps) {
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  const describedBy = [hintId, errorId].filter(Boolean).join(' ') || undefined;

  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={id} className="font-mono text-2xs font-bold uppercase text-muted">
        {label}
      </label>
      <textarea
        id={id}
        className={cn(
          'w-full rounded border bg-panel px-3 py-2 text-sm text-bone placeholder:text-dim focus:outline-none focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent',
          error ? 'border-second' : 'border-line-2',
          className,
        )}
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

export function Checkbox({
  id,
  label,
  checked,
  onChange,
  hint,
}: {
  id: string;
  label: string;
  checked: boolean;
  onChange: (next: boolean) => void;
  hint?: string;
}) {
  const hintId = hint ? `${id}-hint` : undefined;
  return (
    <div className="flex flex-col gap-1">
      <div className="flex min-h-tap items-center gap-3">
        <input
          id={id}
          type="checkbox"
          checked={checked}
          aria-describedby={hintId}
          onChange={(e: ChangeEvent<HTMLInputElement>) => onChange(e.target.checked)}
          className="h-5 w-5 rounded border border-line-2 bg-panel accent-accent"
        />
        <label htmlFor={id} className="font-mono text-xs uppercase tracking-[0.08em] text-bone">
          {label}
        </label>
      </div>
      {hint ? (
        <p id={hintId} className="text-xs text-dim">
          {hint}
        </p>
      ) : null}
    </div>
  );
}

/**
 * Rupees in, paise out — this is the only boundary in the admin panel where a
 * human-typed amount becomes money.
 *
 * The API stores integer paise (₹499 is 49900) and nothing downstream ever
 * divides again. The conversion is done on the digit string, not with a float:
 * "499.5" splits into 499 and 50 and becomes 49900 + 50. Parsing "4.99" as a
 * float and multiplying by 100 gives 498.99999… and a rupee lost per thousand.
 */
export function rupeesToPaise(input: string): number | null {
  const text = input.trim().replace(/[₹,\s]/g, '');
  if (text === '') return null;
  if (!/^-?\d*(\.\d{0,2})?$/.test(text)) return null;
  const negative = text.startsWith('-');
  const unsigned = negative ? text.slice(1) : text;
  const [whole = '', fraction = ''] = unsigned.split('.');
  const rupees = whole === '' ? 0 : Number.parseInt(whole, 10);
  const paisePart = Number.parseInt((fraction + '00').slice(0, 2), 10);
  if (!Number.isFinite(rupees) || !Number.isFinite(paisePart)) return null;
  const total = rupees * 100 + paisePart;
  return negative ? -total : total;
}

/** Paise back into an editable rupee string: 49950 → "499.50", 49900 → "499". */
export function paiseToRupeeInput(paise: number | null | undefined): string {
  if (paise === null || paise === undefined) return '';
  const n = Math.trunc(paise);
  const sign = n < 0 ? '-' : '';
  const abs = Math.abs(n);
  const rupees = Math.trunc(abs / 100);
  const rest = abs % 100;
  if (rest === 0) return `${sign}${rupees}`;
  return `${sign}${rupees}.${rest < 10 ? `0${rest}` : rest}`;
}

export interface PaiseFieldProps {
  id: string;
  label: string;
  /** The rupee text the admin is typing. Kept as a string so "4." is typable. */
  value: string;
  onChange: (next: string) => void;
  error?: string;
  required?: boolean;
  placeholder?: string;
}

/** A rupee input with the paise value it will send spelled out underneath. */
export function PaiseField({
  id,
  label,
  value,
  onChange,
  error,
  required,
  placeholder = '499',
}: PaiseFieldProps) {
  const paise = rupeesToPaise(value);
  const helper =
    value.trim() === ''
      ? 'Rupees. Stored as integer paise.'
      : paise === null
        ? 'Rupees, up to two decimals.'
        : `${formatPaise(paise)} · sent as ${paise} paise`;

  return (
    <Input
      id={id}
      label={label}
      inputMode="decimal"
      value={value}
      placeholder={placeholder}
      required={required}
      hint={helper}
      error={error}
      onChange={(e) => onChange(e.target.value)}
    />
  );
}

/** A labelled read-only pair for detail screens. */
export function DetailRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1 border-b border-line py-2 last:border-b-0 sm:flex-row sm:items-baseline sm:gap-4">
      <span className="font-mono text-2xs font-bold uppercase tracking-[0.12em] text-dim sm:w-40 sm:shrink-0">
        {label}
      </span>
      <span className="text-sm text-bone">{children}</span>
    </div>
  );
}
