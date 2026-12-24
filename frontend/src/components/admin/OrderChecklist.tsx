/**
 * The production checklist on the order detail screen.
 *
 * An order can hold several product lines, and each one is printed on its own.
 * Each line has a tick; the header says how many are done. Ticking is
 * optimistic (the box flips at once and flips back with a message if the
 * server refuses), and it never changes the order's status. When every line
 * is done the screen offers one button for the next step, and the owner
 * presses it.
 */

'use client';

import { useState } from 'react';
import { Button } from '@/components/ui';
import { formatPaise } from '@/lib/money';
import { setOrderItemDone, setOrderStatus } from '@/lib/admin-api';
import type { AdminOrderDetail, AdminOrderEnvelope } from '@/types/admin';
import type { ApiErrorBody, OrderStatus } from '@/types';
import { Notice, Panel } from './Chrome';
import { nextStatuses, transitionLabel } from './order-state';

export function OrderChecklist({
  order,
  allowed,
  onItemDone,
  onUpdated,
}: {
  order: AdminOrderDetail;
  /** Legal moves from the server, or null when it did not say. */
  allowed: OrderStatus[] | null;
  /** Flip one line's tick in the page's copy of the order. */
  onItemDone: (itemId: string, done: boolean) => void;
  onUpdated: (next: AdminOrderEnvelope) => void;
}) {
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [moving, setMoving] = useState(false);

  const cancelled = order.status === 'cancelled';
  const total = order.items.length;
  const done = order.items.filter((item) => item.isDone).length;
  const allDone = total > 0 && done === total;

  async function toggle(itemId: string, next: boolean) {
    setError(null);
    onItemDone(itemId, next);
    const result = await setOrderItemDone(order.id, itemId, next);
    if (!result.ok) {
      onItemDone(itemId, !next);
      setError(result.error);
    }
  }

  /*
   * The next step once everything is printed. Packed is the goal; from
   * "queued" it is not a legal move yet, so the legal step on the way
   * (the plate) is offered instead. Both go through the same status endpoint
   * as the Status panel, and neither is ever pressed for the owner.
   */
  const options = allowed ?? nextStatuses(order.status);
  const target: OrderStatus | null =
    order.status !== 'queued' && order.status !== 'printing'
      ? null
      : options.includes('packed')
        ? 'packed'
        : options.includes('printing')
          ? 'printing'
          : null;

  async function move(to: OrderStatus) {
    setMoving(true);
    setError(null);
    const result = await setOrderStatus(order.id, { to });
    setMoving(false);
    if (result.ok) onUpdated(result.data);
    else setError(result.error);
  }

  return (
    <Panel
      title="Items"
      description={
        total === 0
          ? undefined
          : cancelled
            ? 'Cancelled. Nothing to print.'
            : 'Tick each line when it is printed.'
      }
      actions={
        total > 0 ? (
          <span className="font-mono text-xs tabular-nums text-muted" aria-live="polite">
            {done} of {total} done
          </span>
        ) : undefined
      }
    >
      {error ? (
        <div className="mb-3">
          <Notice tone="bad">{error.message}</Notice>
        </div>
      ) : null}

      <ul className="flex flex-col">
        {order.items.map((item, index) => {
          const id = item.id;
          const checkId = `item-done-${id ?? index}`;
          const ticked = Boolean(item.isDone);
          return (
            <li
              key={id ?? `${item.productName}-${index}`}
              className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line py-1 last:border-b-0"
            >
              <input
                id={checkId}
                type="checkbox"
                checked={ticked}
                disabled={cancelled || !id}
                onChange={(e) => id && void toggle(id, e.target.checked)}
                className="h-6 w-6 shrink-0 rounded border border-line-2 bg-panel accent-accent"
              />
              <label
                htmlFor={checkId}
                className={`flex min-h-tap min-w-0 flex-1 cursor-pointer flex-wrap items-baseline justify-between gap-x-3 gap-y-1 ${
                  ticked ? 'opacity-50' : ''
                }`}
              >
                <span className="min-w-0">
                  <span className={`block text-sm text-bone ${ticked ? 'line-through' : ''}`}>
                    {item.productName}
                    {item.quantity > 1 ? ` × ${item.quantity}` : ''}
                  </span>
                  <span className="block font-mono text-2xs uppercase text-dim">
                    {[item.material, item.colour].filter(Boolean).join(' · ') || '—'}
                  </span>
                </span>
                <span className="font-mono text-xs tabular-nums text-muted">
                  {item.quantity} × {formatPaise(item.unitPricePaise)} ={' '}
                  <span className="text-bone">{formatPaise(item.lineTotalPaise)}</span>
                </span>
              </label>
            </li>
          );
        })}
      </ul>

      {allDone && target ? (
        <div className="mt-4 flex flex-wrap items-center gap-3 border-t border-line pt-4">
          <Button variant="primary" disabled={moving} onClick={() => void move(target)}>
            {moving
              ? 'Saving…'
              : target === 'packed'
                ? 'Mark as packed'
                : transitionLabel(order.status, target)}
          </Button>
          <p className="text-xs text-muted">
            {target === 'packed'
              ? 'Every line is printed.'
              : 'Every line is printed. Move it onto the plate first, then pack it.'}
          </p>
        </div>
      ) : null}
    </Panel>
  );
}
