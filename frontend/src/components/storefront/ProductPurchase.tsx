'use client';

import { useMemo, useState } from 'react';
import { dispatchCart } from '@/lib/cart';
import { formatPaise, unitPaise } from '@/lib/money';
import { leadTimeLabel } from '@/lib/specs';
import { Button } from '@/components/ui';
import type { Product, Variant } from '@/types';
import { SwatchPicker } from './SwatchPicker';

export interface ProductPurchaseProps {
  product: Product;
}

function firstSelectable(variants: readonly Variant[]): Variant | null {
  const ordered = [...variants].sort((a, b) => a.position - b.position);
  return ordered.find((variant) => variant.isAvailable) ?? ordered[0] ?? null;
}

/**
 * The only stateful part of a product page: which colour, and the add-to-cart
 * confirmation. Renders twice — inline on desktop, as the sticky bar on
 * mobile — from one piece of state.
 */
export function ProductPurchase({ product }: ProductPurchaseProps) {
  const [selected, setSelected] = useState<Variant | null>(() => firstSelectable(product.variants));
  const [queued, setQueued] = useState(false);

  const price = useMemo(
    () => unitPaise(product.pricePaise, selected?.priceDeltaPaise ?? 0),
    [product.pricePaise, selected],
  );

  const canOrder = Boolean(selected?.isAvailable);

  function addToCart() {
    if (!selected || !selected.isAvailable) return;
    dispatchCart({ type: 'add', productId: product.id, variantId: selected.id, quantity: 1 });
    setQueued(true);
    window.setTimeout(() => setQueued(false), 1600);
  }

  const label = queued ? 'Queued ✓' : canOrder ? 'Add to cart' : 'Sold out this week';

  return (
    <>
      <div className="rounded-lg border border-line bg-panel p-4">
        <div className="flex items-baseline justify-between gap-4">
          <p className="font-mono text-2xl font-bold text-accent">{formatPaise(price)}</p>
          <p className="font-mono text-2xs uppercase text-muted">{leadTimeLabel(product)}</p>
        </div>

        {product.variants.length > 0 ? (
          <div className="mt-5">
            <p className="font-mono text-2xs font-bold uppercase text-dim">
              Colour
              {selected ? (
                <span className="ml-2 text-muted">&mdash; {selected.colourName}</span>
              ) : null}
            </p>
            <div className="mt-3">
              <SwatchPicker
                variants={product.variants}
                selectedId={selected?.id ?? null}
                onSelect={setSelected}
              />
            </div>
          </div>
        ) : null}

        <Button className="mt-6" size="lg" block disabled={!canOrder} onClick={addToCart}>
          {label}
        </Button>
        <p className="mt-3 text-center font-mono text-2xs uppercase text-dim">
          No account needed · Pay by UPI
        </p>
      </div>

      {/* Mobile sticky bar. Hidden once the inline block is on screen. */}
      <div className="fixed inset-x-0 bottom-0 z-40 border-t border-line bg-panel/95 backdrop-blur lg:hidden">
        <div className="uts-container flex items-center gap-3 py-3">
          <div className="min-w-0">
            <p className="truncate font-mono text-base font-bold text-accent">
              {formatPaise(price)}
            </p>
            <p className="truncate font-mono text-2xs uppercase text-dim">
              {selected ? selected.colourName : leadTimeLabel(product)}
            </p>
          </div>
          <Button className="ml-auto" disabled={!canOrder} onClick={addToCart}>
            {label}
          </Button>
        </div>
      </div>
    </>
  );
}
