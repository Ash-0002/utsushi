/**
 * The filter strip that sits above an admin list.
 *
 * "Reset filters" is part of the strip itself, top right, and always on screen.
 * It is greyed out while nothing is filtered, so the control never appears or
 * disappears and shifts the layout under the pointer.
 *
 * Usage:
 *   <FilterBar active={filtered} onReset={reset} className="sm:grid-cols-3">
 *     <Select … /> <Input … />
 *   </FilterBar>
 */

import type { ReactNode } from 'react';
import { Button } from '@/components/ui';
import { cn } from '@/lib/cn';

export interface FilterBarProps {
  /** True when any filter differs from its default. */
  active: boolean;
  onReset: () => void;
  /** Grid classes for the filter controls, e.g. "sm:grid-cols-3". */
  className?: string;
  children: ReactNode;
}

export function FilterBar({ active, onReset, className, children }: FilterBarProps) {
  return (
    <section className="mb-4 rounded-lg border border-line bg-panel p-4" aria-label="Filters">
      <div className="mb-3 flex items-center justify-between gap-3">
        <span className="font-mono text-xs uppercase tracking-[0.1em] text-muted">Filters</span>
        <Button
          variant="ghost"
          className="!h-9 !min-h-0 px-3"
          disabled={!active}
          onClick={onReset}
        >
          Reset filters
        </Button>
      </div>
      <div className={cn('grid gap-3', className)}>{children}</div>
    </section>
  );
}
