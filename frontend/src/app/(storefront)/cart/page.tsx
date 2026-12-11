'use client';

import Link from 'next/link';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { getProductsByIds } from '@/lib/api-client';
import {
  EMPTY_CART,
  MAX_QUANTITY,
  dispatchCart,
  readCart,
  subscribeCart,
} from '@/lib/cart';
import { formatPaise, linePaise, sumPaise, unitPaise } from '@/lib/money';
import { freeShippingProgress, getShopConfig } from '@/lib/shop-config';
import { leadTimeLabel, primaryMedia } from '@/lib/specs';
import { EmptyState, ProductMedia } from '@/components/storefront';
import { Button, Skeleton, buttonClasses } from '@/components/ui';
import type { ApiErrorBody, Cart, Product, ShopConfig, Variant } from '@/types';

interface PricedLine {
  key: string;
  productId: string;
  variantId: string;
  quantity: number;
  product: Product | null;
  variant: Variant | null;
}

export default function CartPage() {
  const [cart, setCart] = useState<Cart>(EMPTY_CART);
  const [products, setProducts] = useState<Product[] | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [ready, setReady] = useState(false);
  const [shopConfig, setShopConfig] = useState<ShopConfig | null>(null);

  useEffect(() => {
    setCart(readCart());
    setReady(true);
    return subscribeCart(setCart);
  }, []);

  /*
   * The free-delivery threshold comes from the shop settings, the same row the
   * server uses to price shipping. Read here rather than written into the
   * bundle, so this page cannot promise a discount checkout will not give.
   * A failed read leaves it null and the cart simply says nothing about
   * delivery being free.
   */
  useEffect(() => {
    let cancelled = false;
    void getShopConfig().then((config) => {
      if (!cancelled) setShopConfig(config);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  /*
   * Prices are never stored in the cart, so they are re-read on mount. A cart
   * from last week cannot show last week's price.
   */
  const ids = useMemo(() => cart.lines.map((line) => line.productId), [cart.lines]);
  const idKey = useMemo(() => [...new Set(ids)].sort().join(','), [ids]);

  useEffect(() => {
    if (!ready) return;
    if (idKey === '') {
      setProducts([]);
      setError(null);
      return;
    }
    let cancelled = false;
    setError(null);
    void getProductsByIds(idKey.split(',')).then((result) => {
      if (cancelled) return;
      if (result.ok) setProducts(result.data);
      else {
        setProducts([]);
        setError(result.error);
      }
    });
    return () => {
      cancelled = true;
    };
  }, [idKey, ready]);

  const lines: PricedLine[] = useMemo(() => {
    const byId = new Map((products ?? []).map((product) => [product.id, product]));
    return cart.lines.map((line) => {
      const product = byId.get(line.productId) ?? null;
      const variant = product?.variants.find((v) => v.id === line.variantId) ?? null;
      return {
        key: `${line.productId}:${line.variantId}`,
        productId: line.productId,
        variantId: line.variantId,
        quantity: line.quantity,
        product,
        variant,
      };
    });
  }, [cart.lines, products]);

  const subtotalPaise = useMemo(
    () =>
      sumPaise(
        lines.map((line) =>
          line.product
            ? linePaise(
                unitPaise(line.product.pricePaise, line.variant?.priceDeltaPaise ?? 0),
                line.quantity,
              )
            : 0,
        ),
      ),
    [lines],
  );

  const freeShipping = useMemo(
    () => freeShippingProgress(subtotalPaise, shopConfig),
    [subtotalPaise, shopConfig],
  );

  const setQuantity = useCallback((productId: string, variantId: string, quantity: number) => {
    dispatchCart({ type: 'setQuantity', productId, variantId, quantity });
  }, []);

  const remove = useCallback((productId: string, variantId: string) => {
    dispatchCart({ type: 'remove', productId, variantId });
  }, []);

  const loading = !ready || (cart.lines.length > 0 && products === null);

  return (
    <div className="uts-container py-10 md:py-14">
      <h1 className="text-3xl font-bold text-bone md:text-4xl">Cart</h1>
      <p className="mt-3 max-w-[56ch] text-sm text-muted">
        Prices are read fresh every time this page opens, and the total is confirmed by the shop
        when the order is placed.
      </p>

      <div className="mt-8">
        {loading ? (
          <div className="space-y-3" aria-busy="true">
            {Array.from({ length: Math.max(1, cart.lines.length) }, (_, index) => (
              <Skeleton key={index} className="h-28 w-full rounded-lg" />
            ))}
          </div>
        ) : cart.lines.length === 0 ? (
          <EmptyState
            title="Nothing queued yet"
            body="The cart is empty. Objects stay here on this device until you order them."
            action={{ href: '/shop', label: 'Browse the shop' }}
          />
        ) : (
          <div className="grid gap-8 lg:grid-cols-[1fr_320px]">
            <ul className="space-y-3">
              {lines.map((line) => (
                <li
                  key={line.key}
                  className="flex gap-4 rounded-lg border border-line bg-panel p-3"
                >
                  <div className="w-20 shrink-0 sm:w-24">
                    <ProductMedia
                      media={line.product ? primaryMedia(line.product) : null}
                      fallbackAlt={line.product?.name ?? 'Removed object'}
                      sizes="96px"
                    />
                  </div>

                  <div className="min-w-0 flex-1">
                    {line.product ? (
                      <>
                        <Link
                          href={`/p/${line.product.slug}`}
                          className="text-[15px] font-semibold text-bone hover:text-accent"
                        >
                          {line.product.name}
                        </Link>
                        <p className="mt-1 font-mono text-2xs uppercase text-dim">
                          {line.variant ? line.variant.colourName : 'Colour unavailable'}
                          {' · '}
                          {leadTimeLabel(line.product)}
                        </p>
                      </>
                    ) : (
                      <p className="text-[15px] font-semibold text-bone">
                        This object is no longer listed
                      </p>
                    )}

                    <div className="mt-3 flex flex-wrap items-center gap-3">
                      <div className="flex items-center rounded border border-line-2">
                        <button
                          type="button"
                          aria-label="Reduce quantity"
                          className="min-h-tap w-11 font-mono text-sm text-bone hover:text-accent"
                          onClick={() =>
                            setQuantity(line.productId, line.variantId, line.quantity - 1)
                          }
                        >
                          −
                        </button>
                        <span className="min-w-[2.5rem] text-center font-mono text-sm text-bone">
                          {line.quantity}
                        </span>
                        <button
                          type="button"
                          aria-label="Increase quantity"
                          disabled={line.quantity >= MAX_QUANTITY}
                          className="min-h-tap w-11 font-mono text-sm text-bone hover:text-accent disabled:opacity-40"
                          onClick={() =>
                            setQuantity(line.productId, line.variantId, line.quantity + 1)
                          }
                        >
                          +
                        </button>
                      </div>

                      <Button
                        variant="quiet"
                        onClick={() => remove(line.productId, line.variantId)}
                      >
                        Remove
                      </Button>
                    </div>
                  </div>

                  <div className="text-right">
                    {line.product ? (
                      <p className="font-mono text-base font-bold text-accent">
                        {formatPaise(
                          linePaise(
                            unitPaise(line.product.pricePaise, line.variant?.priceDeltaPaise ?? 0),
                            line.quantity,
                          ),
                        )}
                      </p>
                    ) : (
                      <p className="font-mono text-2xs uppercase text-dim">No price</p>
                    )}
                  </div>
                </li>
              ))}
            </ul>

            <aside className="lg:sticky lg:top-24 lg:self-start">
              <div className="rounded-lg border border-line bg-panel p-4">
                {error ? (
                  <p className="mb-4 font-mono text-2xs uppercase text-second">
                    Prices could not be read just now. {error.message}
                  </p>
                ) : null}
                <div className="flex items-baseline justify-between gap-4">
                  <span className="font-mono text-2xs uppercase text-dim">Subtotal</span>
                  <span className="font-mono text-xl font-bold text-accent">
                    {formatPaise(subtotalPaise)}
                  </span>
                </div>
                {/* aria-live: the shortfall changes as quantities change, and a
                    screen reader user should hear it without re-reading the page. */}
                <p className="mt-3 text-sm" aria-live="polite">
                  {freeShipping === null ? (
                    <span className="text-muted">
                      Shipping is added at checkout, and the shop confirms every price before the
                      order is accepted.
                    </span>
                  ) : freeShipping.qualifies ? (
                    <span className="text-accent">
                      Free delivery on this order. The shop still confirms every price before the
                      order is accepted.
                    </span>
                  ) : (
                    <span className="text-muted">
                      <span className="font-mono text-bone">
                        {formatPaise(freeShipping.remainingPaise)} more
                      </span>{' '}
                      for free delivery — it is free on orders of{' '}
                      {formatPaise(freeShipping.thresholdPaise)} or more. Otherwise shipping is
                      added at checkout.
                    </span>
                  )}
                </p>
                <Link href="/checkout" className={`${buttonClasses('primary', 'lg')} mt-5 w-full`}>
                  Checkout
                </Link>
                <Link
                  href="/shop"
                  className="mt-3 block text-center font-mono text-2xs uppercase text-muted hover:text-bone"
                >
                  Keep browsing
                </Link>
              </div>
            </aside>
          </div>
        )}
      </div>
    </div>
  );
}
