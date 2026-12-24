/**
 * /admin/orders/[id] — one order: items, the full address, the audit log, and
 * the two controls that change anything (status and payment).
 */

'use client';

import Link from 'next/link';
import { useParams } from 'next/navigation';
import { useCallback, useEffect, useState } from 'react';
import { buttonClasses } from '@/components/ui';
import { formatPaise } from '@/lib/money';
import { getOrder } from '@/lib/admin-api';
import {
  DetailRow,
  ErrorPanel,
  LoadingRows,
  OrderChecklist,
  OrderPaymentControl,
  OrderStatusControl,
  OrderStatusPill,
  OrderTimeline,
  PageHeader,
  Panel,
  PaymentStatusPill,
  formatDay,
  formatWhen,
} from '@/components/admin';
import type { AdminOrderDetail, AdminOrderEnvelope, OrderLink } from '@/types/admin';
import type { OrderStatus } from '@/types';
import type { ApiErrorBody } from '@/types';

/**
 * Reads allowedTransitions off a response without trusting that it is there.
 *
 * The type says it always is. The type cannot make a running server agree:
 * a backend that has not been restarted since these endpoints were unified
 * still answers a payment PATCH with the bare order, and the first version
 * of this page stored that undefined and crashed on `options.length` the
 * moment anyone marked an order paid. Anything arriving over the wire is
 * input, whatever its declared type claims.
 */
function transitionsFrom(data: AdminOrderEnvelope): OrderStatus[] | null {
  const list = (data as Partial<AdminOrderEnvelope>).allowedTransitions;
  if (Array.isArray(list)) return list;
  console.warn(
    '[admin] response carried no allowedTransitions; falling back to the ' +
      'local state machine. Usually means the API is an older build than ' +
      'this page — restart the Go server.',
  );
  return null;
}

const KIND_LABEL: Record<OrderLink['kind'], string> = {
  return: 'return',
  replacement: 'replacement',
  issue: 'issue',
};

export default function AdminOrderDetailPage() {
  const params = useParams<{ id: string }>();
  const id = typeof params?.id === 'string' ? params.id : '';

  const [order, setOrder] = useState<AdminOrderDetail | null>(null);

  /*

   * Which moves are legal comes from the server, not from a copy of the

   * state machine kept here. Two copies drift, and the one that drifts is

   * always the one that offers a button the API then refuses.

   */

  /*
   * `null` means "the server did not tell us", which is different from "no
   * moves are legal". The control falls back to its own state machine for
   * null and renders nothing for an empty array, so a terminal order and an
   * old backend do not look the same on screen.
   */
  const [allowed, setAllowed] = useState<OrderStatus[] | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  /* A PATCH response is merged rather than swapped in: if the backend answers
   * a status change with a thinner payload than the detail read, the address
   * and items on screen must not vanish. */
  const applyUpdate = useCallback((next: AdminOrderEnvelope) => {
    /*
     * `next.order ?? next` because an un-restarted backend answers the
     * payment and note PATCHes with the bare order rather than the
     * envelope. Spreading an undefined would be silent: React would keep
     * rendering the pre-change order and the operator would think the
     * update had not saved, when in fact it had.
     */
    const order = (next.order ?? (next as unknown as AdminOrderDetail)) || null;
    setOrder((prev) => (prev && order ? { ...prev, ...order } : order));
    setAllowed(transitionsFrom(next));
  }, []);

  /* Flip one line's tick. Used for the optimistic change and for its rollback,
   * so it works on the latest order rather than a snapshot. */
  const setItemDone = useCallback((itemId: string, done: boolean) => {
    setOrder((prev) =>
      prev
        ? {
            ...prev,
            items: prev.items.map((item) =>
              item.id === itemId ? { ...item, isDone: done } : item,
            ),
          }
        : prev,
    );
  }, []);

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await getOrder(id);
      if (cancelled) return;
      setLoading(false);
      if (result.ok) {
        setOrder(result.data.order);
        setAllowed(transitionsFrom(result.data));
      } else setError(result.error);
    })();
    return () => {
      cancelled = true;
    };
  }, [id, attempt]);

  return (
    <>
      <PageHeader
        title={order ? order.orderNumber : 'Order'}
        subtitle={order ? `Placed ${formatWhen(order.createdAt)}` : undefined}
        actions={
          <>
            {order ? (
              <Link
                href={`/admin/orders/new?relatedTo=${encodeURIComponent(order.id)}`}
                className={buttonClasses('ghost', 'md')}
              >
                Create return or replacement
              </Link>
            ) : null}
            <Link href="/admin/orders" className={buttonClasses('quiet', 'md')}>
              Back to queue
            </Link>
          </>
        }
      />

      {loading ? (
        <LoadingRows rows={6} />
      ) : error ? (
        <ErrorPanel error={error} what="load this order" onRetry={retry} />
      ) : !order ? (
        <ErrorPanel
          error={{ code: 'NOT_FOUND', message: 'This order does not exist.' }}
          what="load this order"
        />
      ) : (
        <div className="grid gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
          <div className="flex min-w-0 flex-col gap-4">
            {order.relatedOrder ? (
              <Panel>
                <p className="text-sm text-bone">
                  This is a {KIND_LABEL[order.relatedOrder.kind] ?? order.relatedOrder.kind} for{' '}
                  <Link
                    href={`/admin/orders/${order.relatedOrder.id}`}
                    className="font-mono font-bold text-accent underline-offset-4 hover:underline"
                  >
                    {order.relatedOrder.orderNumber}
                  </Link>
                  .
                </p>
              </Panel>
            ) : null}

            <Panel title="Summary">
              <div className="mb-3 flex flex-wrap items-center gap-2">
                <OrderStatusPill status={order.status} />
                <PaymentStatusPill status={order.paymentStatus} />
                {order.source ? (
                  <span className="font-mono text-2xs uppercase tracking-[0.1em] text-dim">
                    from {order.source}
                  </span>
                ) : null}
              </div>
              <DetailRow label="Total">
                <span className="font-mono tabular-nums text-accent">
                  {formatPaise(order.totalPaise)}
                </span>
              </DetailRow>
              <DetailRow label="Subtotal">
                <span className="font-mono tabular-nums">
                  {formatPaise(order.subtotalPaise ?? 0)}
                </span>
              </DetailRow>
              {order.discountPaise ? (
                <DetailRow label="Discount">
                  <span className="font-mono tabular-nums">
                    &minus;{formatPaise(order.discountPaise)}
                  </span>
                  {order.promoCode ? <span className="ml-2 font-mono">{order.promoCode}</span> : null}
                </DetailRow>
              ) : null}
              <DetailRow label="Shipping">
                <span className="font-mono tabular-nums">
                  {formatPaise(order.shippingPaise ?? 0)}
                </span>
              </DetailRow>
              <DetailRow label="Dispatch by">{formatDay(order.dispatchBy)}</DetailRow>
              {order.paymentRef ? (
                <DetailRow label="Payment ref">
                  <span className="font-mono">{order.paymentRef}</span>
                </DetailRow>
              ) : null}
            </Panel>

            <OrderChecklist
              order={order}
              allowed={allowed}
              onItemDone={setItemDone}
              onUpdated={applyUpdate}
            />

            {order.linkedOrders && order.linkedOrders.length > 0 ? (
              <Panel title="Linked orders" description="Returns and replacements for this order.">
                <ul className="flex flex-col gap-2">
                  {order.linkedOrders.map((link) => (
                    <li
                      key={link.id}
                      className="flex flex-wrap items-center gap-3 rounded border border-line bg-panel-2 px-3 py-2"
                    >
                      <Link
                        href={`/admin/orders/${link.id}`}
                        className="font-mono text-sm font-bold text-accent underline-offset-4 hover:underline"
                      >
                        {link.orderNumber}
                      </Link>
                      <span className="font-mono text-2xs uppercase text-dim">
                        {KIND_LABEL[link.kind] ?? link.kind}
                      </span>
                      {link.status ? <OrderStatusPill status={link.status} /> : null}
                    </li>
                  ))}
                </ul>
              </Panel>
            ) : null}

            <Panel title="Customer and address">
              <DetailRow label="Name">{order.customerName}</DetailRow>
              <DetailRow label="Phone">
                <a
                  href={`tel:${order.phone}`}
                  className="font-mono text-accent underline-offset-4 hover:underline"
                >
                  {order.phone}
                </a>
              </DetailRow>
              {order.email ? (
                <DetailRow label="Email">
                  <span className="break-all">{order.email}</span>
                </DetailRow>
              ) : null}
              <DetailRow label="Address">
                <span className="whitespace-pre-line">
                  {[
                    order.addressLine1,
                    order.addressLine2,
                    `${order.city}, ${order.state}`,
                    order.pincode,
                  ]
                    .filter(Boolean)
                    .join('\n')}
                </span>
              </DetailRow>
              {order.customerNote ? (
                <DetailRow label="Customer note">{order.customerNote}</DetailRow>
              ) : null}
              {order.adminNote ? <DetailRow label="Admin note">{order.adminNote}</DetailRow> : null}
            </Panel>

            <Panel title="Timeline" description="order_events — the only audit log we build.">
              <OrderTimeline events={order.events} />
            </Panel>
          </div>

          <div className="flex min-w-0 flex-col gap-4">
            <OrderStatusControl order={order} allowed={allowed} onUpdated={applyUpdate} />
            <OrderPaymentControl order={order} onUpdated={applyUpdate} />
          </div>
        </div>
      )}
    </>
  );
}
