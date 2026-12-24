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
import { Fragment, useCallback, useEffect, useMemo, useState } from 'react';
import { Input, Select, buttonClasses } from '@/components/ui';
import { formatPaise } from '@/lib/money';
import { listOrderSources, listOrders } from '@/lib/admin-api';
import {
  EmptyPanel,
  ErrorPanel,
  FilterBar,
  LoadingRows,
  ORDER_STATUSES,
  OrderQuickPanel,
  OrderQuickToggle,
  OrderStatusPill,
  orderProgress,
  PAYMENT_STATUSES,
  PageHeader,
  Pager,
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

const SOURCE_PRESETS = ['website', 'instagram', 'whatsapp', 'referral', 'other'];

/** "2/3 done" for the production checklist, or nothing for an order with no lines. */
function doneLabel(order: AdminOrderListItem): string | null {
  if (!order.itemsTotal) return null;
  return `${order.itemsDone ?? 0}/${order.itemsTotal} done`;
}

const PAYMENT_OPTIONS = [
  { value: '', label: 'Any payment' },
  ...PAYMENT_STATUSES.map((s) => ({ value: s, label: s })),
];

export default function AdminOrdersPage() {
  const [status, setStatus] = useState<OrderStatus | ''>('');
  const [paymentStatus, setPaymentStatus] = useState<PaymentStatus | ''>('');
  const [source, setSource] = useState('');
  const [usedSources, setUsedSources] = useState<string[]>([]);
  const [search, setSearch] = useState('');
  const [debounced, setDebounced] = useState('');
  const [page, setPage] = useState(1);

  const [rows, setRows] = useState<AdminOrderListItem[] | null>(null);
  const [meta, setMeta] = useState<PageMeta | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);
  // Which rows have their product list open.
  const [openIds, setOpenIds] = useState<Set<string>>(() => new Set());

  // Typing a phone number should not fire eight requests.
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(search.trim()), 350);
    return () => window.clearTimeout(timer);
  }, [search]);

  // The tags already in use, for the source filter. Without them the filter
  // still offers the common ones.
  useEffect(() => {
    let cancelled = false;
    void (async () => {
      const result = await listOrderSources();
      if (!cancelled && result.ok) setUsedSources(result.data.map((s) => s.source));
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  // Any filter change restarts at page 1; page 4 of a new filter is nonsense.
  useEffect(() => {
    setPage(1);
  }, [status, paymentStatus, source, debounced]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await listOrders({
        status,
        paymentStatus,
        source,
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
  }, [status, paymentStatus, source, debounced, page, attempt]);

  const toggleOpen = useCallback((id: string) => {
    setOpenIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, []);

  // Rows that have something to show, and whether every one of them is open.
  const expandable = useMemo(() => (rows ?? []).filter((o) => o.itemsTotal), [rows]);
  const allOpen = expandable.length > 0 && expandable.every((o) => openIds.has(o.id));
  const toggleAll = useCallback(() => {
    setOpenIds((prev) => {
      const next = new Set(prev);
      if (expandable.every((o) => prev.has(o.id))) {
        expandable.forEach((o) => next.delete(o.id));
      } else {
        expandable.forEach((o) => next.add(o.id));
      }
      return next;
    });
  }, [expandable]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);
  const filtered = useMemo(
    () =>
      status !== '' || paymentStatus !== '' || source !== '' || search !== '' || debounced !== '',
    [status, paymentStatus, source, search, debounced],
  );

  const sourceOptions = useMemo(
    () => [
      { value: '', label: 'Any source' },
      ...Array.from(new Set([...SOURCE_PRESETS, ...usedSources])).map((s) => ({
        value: s,
        label: s,
      })),
    ],
    [usedSources],
  );

  const resetFilters = useCallback(() => {
    setStatus('');
    setPaymentStatus('');
    setSource('');
    setSearch('');
    setDebounced('');
    setPage(1);
  }, []);

  return (
    <>
      <PageHeader
        title="Orders"
        subtitle="Oldest unfulfilled first. Work from the top."
        actions={
          <Link href="/admin/orders/new" className={buttonClasses('primary', 'md')}>
            New order
          </Link>
        }
      />

      <FilterBar active={filtered} onReset={resetFilters} className="sm:grid-cols-2 lg:grid-cols-4">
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
        <Select
          id="order-source"
          label="Source"
          value={source}
          options={sourceOptions}
          onChange={(e) => setSource(e.target.value)}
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
      </FilterBar>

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
                onClick={resetFilters}
              >
                Clear filters
              </button>
            ) : null
          }
        />
      ) : (
        <>
          <div className="mb-2 flex items-center justify-between gap-3">
            <p className="font-mono text-2xs uppercase tracking-[0.1em] text-dim">
              <span className="mr-1 inline-block h-2 w-2 rounded-sm bg-second align-middle" /> all
              printed
              <span className="ml-3 mr-1 inline-block h-2 w-2 rounded-sm bg-warn align-middle" />{' '}
              some printed
            </p>
            {expandable.length > 0 ? (
              <button
                type="button"
                onClick={toggleAll}
                className="min-h-[36px] rounded border border-line px-3 font-mono text-xs uppercase tracking-[0.1em] text-muted transition-colors hover:border-accent hover:text-bone focus-visible:outline focus-visible:outline-2 focus-visible:outline-accent"
              >
                {allOpen ? 'Collapse all' : 'Expand all'}
              </button>
            ) : null}
          </div>

          {/* Desktop: a table. */}
          <div className="hidden overflow-x-auto rounded-lg border border-line bg-panel sm:block">
            <table className="w-full border-collapse text-left">
              <caption className="sr-only">Orders, oldest unfulfilled first</caption>
              <thead>
                <tr className="border-b border-line">
                  {[
                    'Order',
                    'Customer',
                    'Status',
                    'Payment',
                    'Products',
                    'Total',
                    'Waiting',
                    'Dispatch by',
                  ].map((heading) => (
                    <th
                      key={heading}
                      scope="col"
                      className="px-3 py-2 font-mono text-2xs font-bold uppercase tracking-[0.1em] text-dim"
                    >
                      {heading}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows.map((order) => {
                  const waiting = daysSince(order.createdAt);
                  const open = openIds.has(order.id);
                  const progress = orderProgress(order.itemsDone, order.itemsTotal);
                  const complete = progress === 'complete';
                  return (
                    <Fragment key={order.id}>
                      <tr
                        className={`${open ? 'border-line' : 'border-b border-line last:border-b-0'} ${complete ? 'bg-second/10' : ''}`}
                      >
                        <td
                          className={`px-3 py-3 ${complete ? 'border-l-4 border-l-second' : 'border-l-4 border-l-transparent'}`}
                        >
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
                        <td className="px-3 py-3">
                          {order.itemsTotal ? (
                            <OrderQuickToggle
                              open={open}
                              count={order.itemsTotal}
                              label={doneLabel(order)}
                              progress={progress}
                              controls={`quick-${order.id}`}
                              onToggle={() => toggleOpen(order.id)}
                            />
                          ) : (
                            <span className="font-mono text-xs text-muted">—</span>
                          )}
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
                      {open ? (
                        <tr
                          className={`border-b border-line last:border-b-0 ${complete ? 'bg-second/10' : ''}`}
                        >
                          <td colSpan={8} className="px-3 pb-3">
                            <OrderQuickPanel orderId={order.id} id={`quick-${order.id}`} />
                          </td>
                        </tr>
                      ) : null}
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>

          {/* Under 640px: stacked cards. */}
          <ul className="flex flex-col gap-3 sm:hidden">
            {rows.map((order) => {
              const waiting = daysSince(order.createdAt);
              const open = openIds.has(order.id);
              const progress = orderProgress(order.itemsDone, order.itemsTotal);
              return (
                <li key={order.id}>
                  <Link
                    href={`/admin/orders/${order.id}`}
                    className={`block rounded-lg border p-3 transition-colors hover:border-accent ${progress === 'complete' ? 'border-second bg-second/10' : 'border-line bg-panel'}`}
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
                  {order.itemsTotal ? (
                    <div className="mt-2">
                      <OrderQuickToggle
                        open={open}
                        count={order.itemsTotal}
                        label={doneLabel(order)}
                        progress={progress}
                        controls={`quick-m-${order.id}`}
                        onToggle={() => toggleOpen(order.id)}
                      />
                      {open ? (
                        <div className="mt-2">
                          <OrderQuickPanel orderId={order.id} id={`quick-m-${order.id}`} />
                        </div>
                      ) : null}
                    </div>
                  ) : null}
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
