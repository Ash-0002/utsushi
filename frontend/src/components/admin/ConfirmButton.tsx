/**
 * Destructive actions need a confirmation. This is a two-step button rather
 * than a modal: no focus trap to get wrong, and the second press is a real
 * <button> with its own label, so a screen reader hears what changed.
 */

'use client';

import { useEffect, useRef, useState } from 'react';
import { Button, buttonClasses } from '@/components/ui';

export interface ConfirmButtonProps {
  label: string;
  confirmLabel: string;
  question: string;
  onConfirm: () => void;
  disabled?: boolean;
  variant?: 'primary' | 'ghost' | 'quiet';
}

export function ConfirmButton({
  label,
  confirmLabel,
  question,
  onConfirm,
  disabled = false,
  variant = 'ghost',
}: ConfirmButtonProps) {
  const [armed, setArmed] = useState(false);
  const confirmRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    if (armed) confirmRef.current?.focus();
  }, [armed]);

  // Arming expires, so a half-pressed delete cannot sit waiting on screen.
  useEffect(() => {
    if (!armed) return;
    const timer = window.setTimeout(() => setArmed(false), 8000);
    return () => window.clearTimeout(timer);
  }, [armed]);

  if (!armed) {
    return (
      <Button variant={variant} disabled={disabled} onClick={() => setArmed(true)}>
        {label}
      </Button>
    );
  }

  return (
    <span className="inline-flex flex-wrap items-center gap-2 rounded border border-second px-2 py-2">
      <span role="alert" className="font-mono text-2xs uppercase tracking-[0.08em] text-second">
        {question}
      </span>
      <button
        ref={confirmRef}
        type="button"
        className={buttonClasses('primary', 'md')}
        disabled={disabled}
        onClick={() => {
          setArmed(false);
          onConfirm();
        }}
      >
        {confirmLabel}
      </button>
      <Button variant="quiet" onClick={() => setArmed(false)}>
        Keep
      </Button>
    </span>
  );
}
