'use client';

import Link from 'next/link';
import { use, useEffect, useState } from 'react';
import { formatPaise } from '@/lib/money';
import { Skeleton, buttonClasses } from '@/components/ui';
import type { CreatedOrder } from '@/types';

/**
 * Shown straight after checkout. The order details are handed over in
 * sessionStorage rather than refetched, because the public tracking endpoint
 * needs the phone number and we do not want it in a URL.
 *
 * On a refresh or a shared link that storage is gone, so the page degrades to
 * the order number and a link to tracking. It never shows a wrong total.
 */
export default function OrderPlacedPage(
  { params }: { params: Promise<{ orderNumber: string }> },
) {
  const { orderNumber } = use(params);
  const [order, setOrder] = useState<CreatedOrder | null>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    try {
      const raw = sessionStorage.getItem(`uts_order_${orderNumber}`);
      if (raw) setOrder(JSON.parse(raw) as CreatedOrder);
    } catch {
      /* unreadable storage degrades to the summary-less view */
    }
    setReady(true);
  }, [orderNumber]);

  if (!ready) {
    return (
      <div className="uts-container uts-section">
        <Skeleton className="h-12 w-72" />
      </div>
    );
  }

  return (
    <div className="uts-container uts-section">
      <ol className="flex flex-wrap items-center gap-3 font-mono text-[11px] tracking-widest text-dim">
        <li>01 CART</li>
        <li aria-hidden="true" className="h-px w-7 bg-line" />
        <li>02 DELIVERY</li>
        <li aria-hidden="true" className="h-px w-7 bg-accent" />
        <li className="text-accent">03 CONFIRMED</li>
      </ol>

      <div className="mt-10 grid gap-10 lg:grid-cols-[minmax(0,1fr)_340px]">
        <div>
          <p className="font-mono text-xs tracking-widest text-accent">{'// QUEUED FOR PRINTING'}</p>
          <h1 className="mt-5 text-4xl font-bold leading-tight tracking-tight sm:text-5xl">
            It is on the print queue.
          </h1>

          <p className="mt-6 flex flex-wrap items-baseline gap-3">
            <span className="font-mono text-[10px] tracking-widest text-dim">ORDER</span>
            <span className="font-mono text-2xl font-bold tracking-wide">{orderNumber}</span>
          </p>

          <p className="mt-6 max-w-lg leading-relaxed text-muted">
            We have sent a copy to your WhatsApp. You will hear from us twice more: once when the
            object goes on the plate, and once when the parcel leaves.
          </p>

          {order?.whatsappUrl ? (
            <p className="mt-6 text-sm text-muted">
              WhatsApp did not open?{' '}
              <a href={order.whatsappUrl} className="text-accent underline underline-offset-4">
                Send the message again
              </a>
              .
            </p>
          ) : null}

          <section className="mt-10 rounded-lg border border-line">
            <h2 className="border-b border-line bg-panel px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
              WHAT HAPPENS NEXT
            </h2>
            <ol className="space-y-5 px-5 py-6">
              <Step done label="Order received" meta="Just now" />
              <Step label="On the plate" meta="Within 3 days" />
              <Step
                label="Packed and dispatched"
                meta={order?.dispatchBy ? `By ${formatDate(order.dispatchBy)}` : 'In 3–5 days'}
              />
              <Step label="Delivered" meta="2–6 days after dispatch" />
            </ol>
          </section>

          <div className="mt-8 flex flex-wrap gap-3">
            <Link href="/shop" className={buttonClasses('primary')}>
              KEEP BROWSING &rarr;
            </Link>
            <Link href="/track" className={buttonClasses('ghost')}>
              TRACK THIS ORDER
            </Link>
          </div>
        </div>

        <aside className="grid content-start gap-4">
          {order ? (
            <section className="rounded-lg border border-line bg-panel">
              <h2 className="border-b border-line px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
                IN THIS ORDER
              </h2>
              <ul className="divide-y divide-line">
                {order.items.map((item, i) => (
                  <li key={item.id ?? `${item.productName}-${i}`} className="flex gap-3 px-5 py-3 text-sm">
                    <span className="font-mono text-xs text-dim">{item.quantity}&times;</span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate">{item.productName}</span>
                      {item.colour ? (
                        <span className="block font-mono text-[10px] tracking-wide text-dim">
                          {item.colour.toUpperCase()}
                        </span>
                      ) : null}
                    </span>
                    <span className="font-mono text-xs">{formatPaise(item.lineTotalPaise)}</span>
                  </li>
                ))}
              </ul>
              <div className="space-y-2 border-t border-line px-5 py-4 text-sm">
                <div className="flex justify-between text-muted">
                  <span>Subtotal</span>
                  <span className="font-mono text-bone">{formatPaise(order.subtotalPaise)}</span>
                </div>
                <div className="flex justify-between text-muted">
                  <span>Shipping</span>
                  <span className="font-mono text-bone">{formatPaise(order.shippingPaise)}</span>
                </div>
                <div className="flex items-baseline justify-between border-t border-line pt-3">
                  <span className="font-semibold">To pay</span>
                  <span className="font-mono text-xl font-bold text-accent">
                    {formatPaise(order.totalPaise)}
                  </span>
                </div>
              </div>
            </section>
          ) : (
            <section className="rounded-lg border border-line bg-panel px-5 py-4 text-sm leading-relaxed text-muted">
              The summary for this order is not on this device. Open{' '}
              <Link href="/track" className="text-accent underline underline-offset-4">
                tracking
              </Link>{' '}
              with your order number and phone to see it.
            </section>
          )}

          <p className="rounded-lg border border-line bg-panel px-5 py-4 text-sm leading-relaxed text-muted">
            <span className="mb-2 block font-mono text-[10px] tracking-widest text-accent">
              ONE SMALL FAVOUR
            </span>
            Send us a photo when it lands on your desk. Buyer photos go on the product page, and
            they sell better than anything we shoot ourselves.
          </p>
        </aside>
      </div>
    </div>
  );
}

function Step({ done, label, meta }: { done?: boolean; label: string; meta: string }) {
  return (
    <li className="flex items-start gap-4">
      <span
        aria-hidden="true"
        className={
          done
            ? 'mt-1.5 h-3 w-3 shrink-0 rounded-full bg-accent'
            : 'mt-1.5 h-3 w-3 shrink-0 rounded-full border-2 border-line-2'
        }
      />
      <span>
        <span className={done ? 'block font-semibold' : 'block font-semibold text-muted'}>
          {label}
        </span>
        <span className="mt-0.5 block font-mono text-[10px] tracking-widest text-dim">
          {meta.toUpperCase()}
        </span>
      </span>
    </li>
  );
}

function formatDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleDateString('en-IN', { day: 'numeric', month: 'short' });
}
