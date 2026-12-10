'use client';

import { cn } from '@/lib/cn';
import { COLOUR_ANY, COLOUR_OPTIONS } from '@/lib/quote';

export interface ColourChoiceProps {
  value: string;
  onChange: (colourName: string) => void;
}

/**
 * 40px swatches with 10px gaps, the same targets as the shop's SwatchPicker —
 * the 26px dots in the mockup are not tappable on a phone. "No preference" is
 * a first-class choice, not a blank.
 */
export function ColourChoice({ value, onChange }: ColourChoiceProps) {
  return (
    <div role="group" aria-label="Colour" className="grid gap-3">
      <p className="font-mono text-2xs font-bold uppercase tracking-[0.1em] text-muted">Colour</p>
      <div className="flex flex-wrap gap-[10px]">
        {COLOUR_OPTIONS.map((colour) => {
          const selected = colour.name === value;
          return (
            <button
              key={colour.name}
              type="button"
              aria-pressed={selected}
              aria-label={colour.name}
              title={colour.name}
              onClick={() => onChange(colour.name)}
              className={cn(
                'h-10 w-10 rounded border transition-[border-color]',
                selected ? 'border-accent' : 'border-line-2 hover:border-accent',
              )}
            >
              <span
                aria-hidden="true"
                className="block h-full w-full rounded-[2px] border border-void"
                style={{ backgroundColor: colour.hex }}
              />
            </button>
          );
        })}
        <button
          type="button"
          aria-pressed={value === COLOUR_ANY}
          onClick={() => onChange(COLOUR_ANY)}
          className={cn(
            'min-h-tap rounded border px-4 font-mono text-2xs font-bold uppercase tracking-[0.1em] transition-[border-color,color]',
            value === COLOUR_ANY
              ? 'border-accent text-accent'
              : 'border-line-2 text-muted hover:border-accent hover:text-accent',
          )}
        >
          No preference
        </button>
      </div>
      <p className="text-xs leading-relaxed text-dim">
        Selected: <span className="text-muted">{value}</span>. These are the shades we print most
        often — we confirm the exact spool with your quote.
      </p>
    </div>
  );
}
