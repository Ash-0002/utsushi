import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';

export type BadgeTone = 'accent' | 'second' | 'muted' | 'outline';

const tones: Record<BadgeTone, string> = {
  accent: 'bg-accent text-accent-ink',
  second: 'bg-second text-accent-ink',
  muted: 'bg-panel-2 text-muted',
  outline: 'border border-line-2 text-muted',
};

export interface BadgeProps {
  children: ReactNode;
  tone?: BadgeTone;
  className?: string;
}

export function Badge({ children, tone = 'outline', className }: BadgeProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center rounded px-2 py-1 font-mono text-2xs font-bold uppercase',
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}
