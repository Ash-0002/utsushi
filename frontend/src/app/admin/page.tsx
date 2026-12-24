/**
 * /admin — the dashboard.
 *
 * One call to GET /admin/dashboard. Every number is mono, per the design
 * system, and the worklist is the point of the screen: the five oldest orders
 * that still owe the customer something.
 */

'use client';

import Link from 'next/link';
import { useCallback, useEffect, useState } from 'react';
import { buttonClasses } from '@/components/ui';
import { formatPaise } from '@/lib/money';
import { getDashboard } from '@/lib/admin-api';
import {
  ErrorPanel,
  EmptyPanel,
  LoadingTiles,
  LoadingRows,
  OrderStatusPill,
  PageHeader,
  Panel,
  PaymentStatusPill,
  StatTile,
  ORDER_STATUSES,
  daysSince,
  formatWhen,
} from '@/components/admin';
import type { AdminDashboard } from '@/types/admin';
import type { ApiErrorBody, OrderStatus } from '@/types';

export default function AdminDashboardPage() {
  const [data, setData] = useState<AdminDashboard | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await getDashboard();
      if (cancelled) return;
      setLoading(false);
      if (result.ok) setData(result.data);
      else setError(result.error);
    })();
    return () => {
      cancelled = true;
    };
  }, [attempt]);

  const counts: Partial<Record<OrderStatus, number>> = data?.ordersByStatus ?? {};
  const worklist = data?.oldestUnfulfilled ?? [];

  return (
    <>
      <PageHeader
        title="Dashboard"
        subtitle="What is waiting, what came in, what was paid."
        actions={
          <Link href="/admin/orders" className={buttonClasses('ghost', 'md')}>
            Open the queue
          </Link>
        }
      />

      {loading ? (
        <div className="flex flex-col gap-6">
          <LoadingTiles tiles={4} />
          <LoadingRows rows={5} />
        </div>
      ) : error ? (
        <ErrorPanel error={error} what="load the dashboard" onRetry={retry} />
      ) : !data ? (
        <EmptyPanel title="Nothing to show yet" body="The dashboard returned no data." />
      ) : (
        <div className="flex flex-col gap-6">
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <StatTile
              label="Revenue today"
              value={formatPaise(data.revenueTodayPaise ?? 0)}
              note="paid orders"
              emphasis
            />
            <StatTile
              label="Revenue this week"
              value={formatPaise(data.revenueThisWeekPaise ?? 0)}
              note="paid orders"
            />
            <StatTile
              label="New orders"
              value={String(counts.received ?? 0)}
              note="status received"
              href="/admin/orders"
            />
            <StatTile
              label="New quotes"
              value={String(data.newQuoteCount ?? 0)}
              note="awaiting a price"
              href="/admin/quotes"
            />
          </div>

          <Panel title="Orders by status" description="Counts straight from the orders table.">
            <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-7">
              {ORDER_STATUSES.map((status) => (
                <div key={status} className="rounded border border-line bg-panel-2 px-3 py-2">
                  <dt className="font-mono text-2xs font-bold uppercase tracking-[0.1em] text-dim">
                    {status}
                  </dt>
                  <dd className="mt-1 font-mono text-xl font-bold tabular-nums text-bone">
                    {counts[status] ?? 0}
                  </dd>
                </div>
              ))}
            </dl>
          </Panel>

          <Panel
            title="Orders by source"
            description="Last 30 days, cancelled orders left out."
          >
            {data.ordersBySource && data.ordersBySource.length > 0 ? (
              <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-7">
                {data.ordersBySource.map((entry) => (
                  <div key={entry.source} className="rounded border border-line bg-panel-2 px-3 py-2">
                    <dt className="truncate font-mono text-2xs font-bold uppercase tracking-[0.1em] text-dim">
                      {entry.source}
                    </dt>
                    <dd className="mt-1 font-mono text-xl font-bold tabular-nums text-bone">
                      {entry.count}
                    </dd>
                  </div>
                ))}
              </dl>
            ) : (
              <p className="font-mono text-xs uppercase tracking-[0.1em] text-dim">
                No orders in the last 30 days.
              </p>
            )}
          </Panel>

          <Panel
            title="Worklist — five oldest unfulfilled"
            description="Oldest first. This is the order they should come off the plate in."
            actions={
              <Link href="/admin/orders" className={buttonClasses('quiet', 'md')}>
                All orders
              </Link>
            }
          >
            {worklist.length === 0 ? (
              <EmptyPanel
                title="Queue empty"
                body="Every order has shipped. Enjoy it while it lasts."
              />
            ) : (
              <ul className="flex flex-col gap-2">
                {worklist.map((order) => {
                  const waiting = daysSince(order.createdAt);
                  return (
                    <li key={order.id}>
                      <Link
                        href={`/admin/orders/${order.id}`}
                        className="flex flex-wrap items-center gap-3 rounded border border-line bg-panel-2 px-3 py-3 transition-colors hover:border-accent"
                      >
                        <span className="font-mono text-sm font-bold text-accent">
                          {order.orderNumber}
                        </span>
                        <span className="min-w-0 flex-1 truncate text-sm text-bone">
                          {order.customerName}
                        </span>
                        <OrderStatusPill status={order.status} />
                        <PaymentStatusPill status={order.paymentStatus} />
                        <span className="font-mono text-sm tabular-nums text-bone">
                          {formatPaise(order.totalPaise)}
                        </span>
                        <span className="font-mono text-2xs uppercase text-dim">
                          {waiting === null ? formatWhen(order.createdAt) : `waiting ${waiting}d`}
                        </span>
                      </Link>
                    </li>
                  );
                })}
              </ul>
            )}
          </Panel>

          {data.lowAvailability && data.lowAvailability.length > 0 ? (
            <Panel title="Colours marked unavailable" description="Fix or hide these.">
              <ul className="flex flex-wrap gap-2">
                {data.lowAvailability.map((variant) => (
                  <li key={`${variant.productId}-${variant.colourName}`}>
                    <Link
                      href={`/admin/products/${variant.productId}`}
                      className="flex items-center gap-2 rounded border border-line px-3 py-2 font-mono text-xs text-muted transition-colors hover:border-accent hover:text-bone"
                    >
                      <span
                        aria-hidden="true"
                        className="h-4 w-4 rounded-full border border-line-2"
                        style={{ backgroundColor: variant.colourHex }}
                      />
                      {variant.productName} · {variant.colourName}
                    </Link>
                  </li>
                ))}
              </ul>
            </Panel>
          ) : null}
        </div>
      )}
    </>
  );
}
