import Link from 'next/link';
import { cn } from '@/lib/cn';
import { formatPaise, discountPercent } from '@/lib/money';
import { leadTimeLabel, primaryMedia } from '@/lib/specs';
import type { Product, Variant } from '@/types';
import { Badge } from '@/components/ui';
import { ProductMedia } from './ProductMedia';
import { SpecLine } from './SpecLine';

/** Non-interactive swatches: on a card they are information, not a control. */
function SwatchRow({ variants }: { variants: readonly Variant[] }) {
  const ordered = [...variants].sort((a, b) => a.position - b.position).slice(0, 5);
  if (ordered.length === 0) return null;
  return (
    <ul className="flex items-center gap-[6px]" aria-label="Colours">
      {ordered.map((variant) => (
        <li
          key={variant.id || variant.colourName}
          title={
            variant.isAvailable
              ? variant.colourName
              : `${variant.colourName} — not available this week`
          }
          className={cn(
            'h-[14px] w-[14px] rounded-[2px] border border-line-2',
            !variant.isAvailable && 'opacity-[0.35]',
          )}
          style={{ backgroundColor: variant.colourHex }}
        >
          <span className="sr-only">
            {variant.colourName}
            {variant.isAvailable ? '' : ' (not available this week)'}
          </span>
        </li>
      ))}
    </ul>
  );
}

export interface ProductCardProps {
  product: Product;
  /** First card in the viewport gets the eager image. */
  priority?: boolean;
}

export function ProductCard({ product, priority = false }: ProductCardProps) {
  const discount = discountPercent(product.pricePaise, product.compareAtPaise);

  return (
    <article className="group h-full">
      <Link
        href={`/p/${product.slug}`}
        className="flex h-full flex-col rounded-lg border border-line bg-panel p-3 transition-[transform,border-color] duration-[180ms] hover:-translate-y-[5px] hover:border-accent focus-visible:-translate-y-[5px] focus-visible:border-accent"
      >
        <div className="relative">
          <ProductMedia
            media={primaryMedia(product)}
            fallbackAlt={product.name}
            priority={priority}
            sizes="(min-width: 1024px) 280px, (min-width: 640px) 33vw, 50vw"
          />
          {discount ? (
            <Badge tone="accent" className="absolute left-2 top-2">
              -{discount}%
            </Badge>
          ) : null}
        </div>

        <h3 className="mt-4 text-[15px] font-semibold leading-snug text-bone">{product.name}</h3>

        <div className="mt-1 min-h-[14px]">
          <SpecLine product={product} reveal />
        </div>

        <p className="mt-2 font-mono text-2xs uppercase text-muted">{leadTimeLabel(product)}</p>

        <div className="mt-auto pt-4">
          <div className="h-px bg-line" />
          <div className="mt-3 flex items-center justify-between gap-3">
            <p className="font-mono text-base font-bold text-accent">
              {formatPaise(product.pricePaise)}
              {product.compareAtPaise ? (
                <span className="ml-2 font-normal text-2xs text-dim line-through">
                  {formatPaise(product.compareAtPaise)}
                </span>
              ) : null}
            </p>
            <SwatchRow variants={product.variants ?? []} />
          </div>
        </div>
      </Link>
    </article>
  );
}
