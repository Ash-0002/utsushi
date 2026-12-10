import { cn } from '@/lib/cn';
import { specLine } from '@/lib/specs';
import type { Product } from '@/types';

export interface SpecLineProps {
  product: Pick<Product, 'material' | 'layerHeightMm' | 'weightG'>;
  /** Grid cards hide the spec line at rest and reveal it on hover or focus. */
  reveal?: boolean;
  className?: string;
}

/** `PLA+ / 0.24 / 66 G` — mono, 10px, --dim. The specs are the selling point. */
export function SpecLine({ product, reveal = false, className }: SpecLineProps) {
  return (
    <p
      className={cn(
        'font-mono text-2xs uppercase text-dim',
        reveal &&
          'opacity-0 transition-opacity duration-[180ms] group-hover:opacity-100 group-focus-within:opacity-100',
        className,
      )}
    >
      {specLine(product)}
    </p>
  );
}
