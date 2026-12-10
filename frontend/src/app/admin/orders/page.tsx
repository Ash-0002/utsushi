/**
 * /admin/orders — the work queue.
 *
 * No sort control: the API's default is oldest unfulfilled first, which is the
 * order the printer should work in, and offering "newest first" would invite
 * someone to work the wrong end of the queue.
 *
 * Under 640px the table becomes stacked cards. Both render the same data from
 * the same state; neither is a second source of truth.
 */

'use client';

import Link from 'next/link';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { Input, Select } from '@/components/ui';
import { formatPaise } from '@/lib/money';
import { listOrders } from '@/lib/admin-api';
import {
  EmptyPanel,
  ErrorPanel,
  LoadingRows,
  ORDER_STATUSES,
  OrderStatusPill,
  PAYMENT_STATUSES,
  PageHeader,
  Pager,
  Panel,
  PaymentStatusPill,
  daysSince,
  formatDay,
} from '@/components/admin';
import type { AdminOrderListItem } from '@/types/admin';
import type { ApiErrorBody, OrderStatus, PageMeta, PaymentStatus } from '@/types';

const LIMIT = 20;

const STATUS_OPTIONS = [
  { value: '', label: 'Any status' },
  ...ORDER_STATUSES.map((s) => ({ value: s, label: s })),
];

const PAYMENT_OPTIONS = [
  { value: '', label: 'Any payment' },
  ...PAYMENT_STATUSES.map((s) => ({ value: s, label: s })),
];

export default function AdminOrdersPage() {
  const [status, setStatus] = useState<OrderStatus | ''>('');
  const [paymentStatus, setPaymentStatus] = useState<PaymentStatus | ''>('');
  const [search, setSearch] = useState('');
  const [debounced, setDebounced] = useState('');
  const [page, setPage] = useState(1);

  const [rows, setRows] = useState<AdminOrderListItem[] | null>(null);
  const [meta, setMeta] = useState<PageMeta | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);

  // Typing a phone number should not fire eight requests.
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(search.trim()), 350);
    return () => window.clearTimeout(timer);
  }, [search]);

  // Any filter change restarts at page 1; page 4 of a new filter is nonsense.
  useEffect(() => {
    setPage(1);
  }, [status, paymentStatus, debounced]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await listOrders({
        status,
        paymentStatus,
        q: debounced,
        page,
        limit: LIMIT,
      });
      if (cancelled) return;
      setLoading(false);
      if (result.ok) {
        setRows(result.data);
        setMeta(result.meta ?? null);
      } else {
        setRows(null);
        setError(result.error);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [status, paymentStatus, debounced, page, attempt]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);
  const filtered = useMemo(
    () => status !== '' || paymentStatus !== '' || debounced !== '',
    [status, paymentStatus, debounced],
  );

  return (
    <>
      <PageHeader
        title="Orders"
        subtitle="Oldest unfulfilled first. Work from the top."
      />

      <Panel className="mb-4">
        <div className="grid gap-3 sm:grid-cols-3">
          <Select
            id="order-status"
            label="Status"
            value={status}
            options={STATUS_OPTIONS}
            onChange={(e) => setStatus(e.target.value as OrderStatus | '')}
          />
          <Select
            id="order-payment"
            label="Payment"
            value={paymentStatus}
            options={PAYMENT_OPTIONS}
            onChange={(e) => setPaymentStatus(e.target.value as PaymentStatus | '')}
          />
          <Input
            id="order-search"
            label="Search"
            type="search"
            placeholder="UTS-00041 or 9876543210"
            hint="Order number or phone."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>
      </Panel>

      {loading && rows === null ? (
        <LoadingRows rows={6} />
      ) : error ? (
        <ErrorPanel error={error} what="load the queue" onRetry={retry} />
      ) : !rows || rows.length === 0 ? (
        <EmptyPanel
          title={filtered ? 'No orders match' : 'No orders yet'}
          body={
            filtered
              ? 'Nothing in the queue matches these filters.'
              : 'The first order will appear here the moment checkout is used.'
          }
          action={
            filtered ? (
              <button
                type="button"
                className="font-mono text-xs uppercase tracking-[0.1em] text-accent underline"
                onClick={() => {
                  setStatus('');
                  setPaymentStatus('');
                  setSearch('');
                }}
              >
                Clear filters
              </button>
            ) : null
          }
        />
      ) : (
        <>
          {/* Desktop: a table. */}
          <div className="hidden overflow-x-auto rounded-lg border border-line bg-panel sm:block">
            <table className="w-full border-collapse text-left">
              <caption className="sr-only">Orders, oldest unfulfilled first</caption>
              <thead>
                <tr className="border-b border-line">
                  {['Order', 'Customer', 'Status', 'Payment', 'Total', 'Waiting', 'Dispatch by'].map(
                    (heading) => (
                      <th
                        key={heading}
                        scope="col"
                        className="px-3 py-2 font-mono text-2xs font-bold uppercase tracking-[0.1em] text-dim"
                      >
                        {heading}
                      </th>
                    ),
                  )}
                </tr>
              </thead>
              <tbody>
                {rows.map((order) => {
                  const waiting = daysSince(order.createdAt);
                  return (
                    <tr key={order.id} className="border-b border-line last:border-b-0">
                      <td className="px-3 py-3">
                        <Link
                          href={`/admin/orders/${order.id}`}
                          className="font-mono text-sm font-bold text-accent underline-offset-4 hover:underline"
                        >
                          {order.orderNumber}
                        </Link>
                      </td>
                      <td className="px-3 py-3 text-sm text-bone">
                        {order.customerName}
                        <span className="mt-1 block font-mono text-2xs text-dim">
                          {order.phone}
                        </span>
                      </td>
                      <td className="px-3 py-3">
                        <OrderStatusPill status={order.status} />
                      </td>
                      <td className="px-3 py-3">
                        <PaymentStatusPill status={order.paymentStatus} />
                      </td>
                      <td className="px-3 py-3 font-mono text-sm tabular-nums text-bone">
                        {formatPaise(order.totalPaise)}
                      </td>
                      <td className="px-3 py-3 font-mono text-xs tabular-nums text-muted">
                        {waiting === null ? '—' : `${waiting}d`}
                      </td>
                      <td className="px-3 py-3 font-mono text-xs text-muted">
                        {formatDay(order.dispatchBy)}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>

          {/* Under 640px: stacked cards. */}
          <ul className="flex flex-col gap-3 sm:hidden">
            {rows.map((order) => {
              const waiting = daysSince(order.createdAt);
              return (
                <li key={order.id}>
                  <Link
                    href={`/admin/orders/${order.id}`}
                    className="block rounded-lg border border-line bg-panel p-3 transition-colors hover:border-accent"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono text-sm font-bold text-accent">
                        {order.orderNumber}
                      </span>
                      <span className="font-mono text-sm tabular-nums text-bone">
                        {formatPaise(order.totalPaise)}
                      </span>
                    </div>
                    <p className="mt-2 text-sm text-bone">{order.customerName}</p>
                    <p className="font-mono text-2xs text-dim">{order.phone}</p>
                    <div className="mt-3 flex flex-wrap items-center gap-2">
                      <OrderStatusPill status={order.status} />
                      <PaymentStatusPill status={order.paymentStatus} />
                      <span className="font-mono text-2xs uppercase text-dim">
                        {waiting === null ? '' : `waiting ${waiting}d`}
                      </span>
                    </div>
                  </Link>
                </li>
              );
            })}
          </ul>

          <Pager
            page={meta?.page ?? page}
            totalPages={meta?.totalPages ?? 1}
            total={meta?.total}
            busy={loading}
            onPage={setPage}
          />
        </>
      )}
    </>
  );
}
