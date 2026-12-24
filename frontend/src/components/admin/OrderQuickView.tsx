/**
 * The "what is in this order" dropdown on the orders list.
 *
 * <OrderQuickToggle> is the small button; <OrderQuickPanel> is the list it
 * opens. The list is fetched the first time a row is opened (the list API
 * only carries counts) and kept, so closing and reopening costs nothing.
 */

'use client';

import { useEffect, useState } from 'react';
import { formatPaise } from '@/lib/money';
import { getOrder } from '@/lib/admin-api';
import type { AdminOrderItem } from '@/types/admin';
import type { ApiErrorBody } from '@/types';

/** How far along an order's checklist is. Drives the colours on the list. */
export type OrderProgress = 'complete' | 'partial' | 'none';

export function orderProgress(done: number | undefined, total: number | undefined): OrderProgress {
  if (!total) return 'none';
  const d = done ?? 0;
  if (d >= total) return 'complete';
  return d > 0 ? 'partial' : 'none';
}

const TOGGLE_TONES: Record<OrderProgress, string> = {
  // Everything printed: solid green, so it stands out down a long list.
  complete: 'border-second bg-second text-accent-ink hover:bg-second/90',
  // Some lines printed: ochre, "needs attention".
  partial: 'border-warn/60 bg-warn/10 text-warn hover:border-warn',
  none: 'border-line text-muted hover:border-accent hover:text-bone',
};

export function OrderQuickToggle({
  open,
  count,
  label,
  progress = 'none',
  controls,
  onToggle,
}: {
  open: boolean;
  /** Number of product lines in the order. */
  count: number;
  /** Optional progress text, e.g. "2/3 done". */
  label?: string | null;
  progress?: OrderProgress;
  controls: string;
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onToggle}
      aria-expanded={open}
      aria-controls={controls}
      className={`inline-flex min-h-[36px] items-center gap-2 rounded border px-2 py-1 font-mono text-xs transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-accent ${TOGGLE_TONES[progress]}`}
    >
      <span
        aria-hidden="true"
        className={open ? 'rotate-90 transition-transform' : 'transition-transform'}
      >
        ▸
      </span>
      <span>
        {count} {count === 1 ? 'product' : 'products'}
      </span>
      {label ? <span className={progress === 'none' ? 'text-dim' : ''}>· {label}</span> : null}
      {progress === 'complete' ? <span aria-label="All printed">✓</span> : null}
    </button>
  );
}

export function OrderQuickPanel({ orderId, id }: { orderId: string; id: string }) {
  const [items, setItems] = useState<AdminOrderItem[] | null>(null);
  const [source, setSource] = useState<string | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      const result = await getOrder(orderId);
      if (cancelled) return;
      if (result.ok) {
        setItems(result.data.order.items);
        setSource(result.data.order.source ?? null);
      } else {
        setError(result.error);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [orderId]);

  return (
    <div id={id} className="rounded-md border border-line bg-paper p-3">
      {error ? (
        <p className="text-sm text-danger" role="alert">
          Could not load the products. Close this and open it again.
        </p>
      ) : items === null ? (
        <p className="font-mono text-xs text-dim">Loading products…</p>
      ) : (
        <>
          <ul className="flex flex-col gap-1">
            {items.map((item, index) => (
              <li
                key={item.id ?? index}
                className={`flex items-center justify-between gap-3 rounded border-l-4 px-3 py-2 ${
                  item.isDone ? 'border-second bg-second/15' : 'border-transparent'
                }`}
              >
                <div className="min-w-0">
                  <p
                    className={
                      item.isDone ? 'text-sm font-medium text-second' : 'text-sm text-bone'
                    }
                  >
                    {item.productName}
                  </p>
                  <p className="font-mono text-2xs text-dim">
                    {[item.material, item.colour].filter(Boolean).join(' · ') || 'Custom item'}
                  </p>
                </div>
                <div className="shrink-0 text-right font-mono text-xs tabular-nums text-muted">
                  <span>
                    {item.quantity} × {formatPaise(item.unitPricePaise)}
                  </span>
                  <span className="ml-2 text-bone">{formatPaise(item.lineTotalPaise)}</span>
                  <span
                    className={`ml-2 inline-flex h-5 w-5 items-center justify-center rounded-full text-xs align-middle ${
                      item.isDone
                        ? 'bg-second font-bold text-accent-ink'
                        : 'border border-line text-dim'
                    }`}
                    aria-label={item.isDone ? 'Printed' : 'Not printed yet'}
                  >
                    {item.isDone ? '✓' : ''}
                  </span>
                </div>
              </li>
            ))}
          </ul>
          {source ? <p className="mt-2 font-mono text-2xs text-dim">Source: {source}</p> : null}
        </>
      )}
    </div>
  );
}
