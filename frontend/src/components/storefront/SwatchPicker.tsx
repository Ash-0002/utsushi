'use client';

import { cn } from '@/lib/cn';
import type { Variant } from '@/types';

export interface SwatchPickerProps {
  variants: readonly Variant[];
  selectedId: string | null;
  onSelect: (variant: Variant) => void;
  /** Rendered as the group's accessible name. */
  label?: string;
}

/**
 * 40px targets with 10px gaps — the 26px dots in the mockup are not tappable.
 * An unavailable colour renders at 35% opacity and disabled, never hidden:
 * "we print this, just not this week" is information.
 */
export function SwatchPicker({
  variants,
  selectedId,
  onSelect,
  label = 'Colour',
}: SwatchPickerProps) {
  const ordered = [...variants].sort((a, b) => a.position - b.position);

  return (
    <div role="group" aria-label={label} className="flex flex-wrap gap-[10px]">
      {ordered.map((variant) => {
        const selected = variant.id === selectedId;
        return (
          <button
            key={variant.id}
            type="button"
            disabled={!variant.isAvailable}
            aria-pressed={selected}
            aria-label={
              variant.isAvailable
                ? variant.colourName
                : `${variant.colourName} — not available this week`
            }
            title={variant.colourName}
            onClick={() => onSelect(variant)}
            className={cn(
              'h-10 w-10 rounded border transition-[border-color,transform]',
              selected ? 'border-accent' : 'border-line-2',
              variant.isAvailable
                ? 'hover:border-accent'
                : 'cursor-not-allowed opacity-[0.35]',
            )}
          >
            <span
              className="block h-full w-full rounded-[2px] border border-void/40"
              style={{ backgroundColor: variant.colourHex }}
            />
          </button>
        );
      })}
    </div>
  );
}
