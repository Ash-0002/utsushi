import Link from 'next/link';
import { cn } from '@/lib/cn';
import type { Product } from '@/types';
import { ProductCard } from './ProductCard';

/**
 * The catalogue is thin by design, so the last row is rounded off with the
 * custom-print tile rather than left half empty. The tile stretches across
 * whatever columns are left over at each breakpoint: 2-up on phones, 3-up on
 * tablets, 4-up on desktop.
 */
const SPAN_SM: Record<number, string> = { 1: '', 2: 'col-span-2' };
const SPAN_MD: Record<number, string> = {
  1: '',
  2: 'sm:col-span-2',
  3: 'sm:col-span-3',
};
const SPAN_LG: Record<number, string> = {
  1: '',
  2: 'lg:col-span-2',
  3: 'lg:col-span-3',
  4: 'lg:col-span-4',
};

function spanFor(count: number, columns: number): number {
  const remainder = count % columns;
  return remainder === 0 ? columns : columns - remainder;
}

function CustomPrintTile({ className }: { className?: string }) {
  return (
    <Link
      href="/custom"
      className={cn(
        'group relative flex min-h-[220px] flex-col justify-end overflow-hidden rounded-lg border border-dashed border-line-2 bg-band p-4 transition-[transform,border-color] duration-[180ms] hover:-translate-y-[5px] hover:border-accent',
        className,
      )}
    >
      <div className="uts-layers absolute inset-0 opacity-50" />
      <div className="relative">
        <p className="font-mono text-2xs uppercase text-accent">Nothing here fits?</p>
        <h3 className="mt-2 text-lg font-bold text-bone">Send your own file</h3>
        <p className="mt-1 max-w-[32ch] text-sm text-muted">
          STL or STEP, a photo, or a sentence describing it. We quote in a day.
        </p>
      </div>
    </Link>
  );
}

export interface ProductGridProps {
  products: readonly Product[];
  /** Set false on rails where the custom tile would be noise. */
  roundWithCustomTile?: boolean;
  className?: string;
}

export function ProductGrid({
  products,
  roundWithCustomTile = true,
  className,
}: ProductGridProps) {
  const count = products.length;
  const tileClass = roundWithCustomTile
    ? cn(
        SPAN_SM[spanFor(count, 2)],
        SPAN_MD[spanFor(count, 3)],
        SPAN_LG[spanFor(count, 4)],
      )
    : '';

  return (
    <div className={cn('grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 lg:gap-4', className)}>
      {products.map((product, index) => (
        <ProductCard key={product.id || product.slug} product={product} priority={index < 2} />
      ))}
      {roundWithCustomTile ? <CustomPrintTile className={tileClass} /> : null}
    </div>
  );
}
