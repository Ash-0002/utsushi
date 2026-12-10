/**
 * The small furniture every admin screen reuses: panels, stat tiles, pills,
 * and the three states that FRONTEND_FLOW.md requires of every list and detail
 * screen — loading (a skeleton in the shape of the content), empty (a sentence
 * and one action), error (what failed plus a retry).
 */

'use client';

import type { ReactNode } from 'react';
import { Badge, Button, Skeleton } from '@/components/ui';
import { cn } from '@/lib/cn';
import type { ApiErrorBody, OrderStatus, PaymentStatus } from '@/types';
import type { QuoteStatus } from '@/types/admin';
import { orderTone, paymentTone, quoteTone } from './order-state';

/* ----------------------------------------------------------------- layout */

export function PageHeader({
  title,
  subtitle,
  actions,
}: {
  title: string;
  subtitle?: string;
  actions?: ReactNode;
}) {
  return (
    <header className="mb-6 flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="font-mono text-lg font-bold uppercase tracking-[0.12em] text-bone">
          {title}
        </h1>
        {subtitle ? <p className="mt-1 text-sm text-muted">{subtitle}</p> : null}
      </div>
      {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
    </header>
  );
}

export function Panel({
  title,
  description,
  actions,
  children,
  className,
}: {
  title?: string;
  description?: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn('rounded-lg border border-line bg-panel', className)}>
      {title ? (
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-4 py-3">
          <div>
            <h2 className="font-mono text-2xs font-bold uppercase tracking-[0.12em] text-muted">
              {title}
            </h2>
            {description ? <p className="mt-1 text-xs text-dim">{description}</p> : null}
          </div>
          {actions ? <div className="flex items-center gap-2">{actions}</div> : null}
        </div>
      ) : null}
      <div className="p-4">{children}</div>
    </section>
  );
}

/** Stat tiles are mono, per DESIGN_SYSTEM.md: anything measurable is mono. */
export function StatTile({
  label,
  value,
  note,
  href,
  emphasis = false,
}: {
  label: string;
  value: string;
  note?: string;
  href?: string;
  emphasis?: boolean;
}) {
  const body = (
    <>
      <span className="font-mono text-2xs font-bold uppercase tracking-[0.12em] text-dim">
        {label}
      </span>
      <span
        className={cn(
          'mt-2 block font-mono text-2xl font-bold tabular-nums',
          emphasis ? 'text-accent' : 'text-bone',
        )}
      >
        {value}
      </span>
      {note ? <span className="mt-1 block font-mono text-2xs text-dim">{note}</span> : null}
    </>
  );

  if (href) {
    return (
      <a
        href={href}
        className="block rounded-lg border border-line bg-panel p-4 transition-colors hover:border-accent"
      >
        {body}
      </a>
    );
  }
  return <div className="rounded-lg border border-line bg-panel p-4">{body}</div>;
}

/* ------------------------------------------------------------------ pills */

export function OrderStatusPill({ status }: { status: OrderStatus }) {
  return <Badge tone={orderTone(status)}>{status}</Badge>;
}

export function PaymentStatusPill({ status }: { status: PaymentStatus }) {
  return <Badge tone={paymentTone(status)}>{status}</Badge>;
}

export function QuoteStatusPill({ status }: { status: QuoteStatus }) {
  return <Badge tone={quoteTone(status)}>{status}</Badge>;
}

/* ----------------------------------------------------------------- states */

/** Rows in the shape of the table they stand in for. Never a spinner. */
export function LoadingRows({ rows = 5, className }: { rows?: number; className?: string }) {
  return (
    <div className={cn('flex flex-col gap-2', className)} aria-busy="true">
      <Skeleton className="h-10 w-full" label="Loading" />
      {Array.from({ length: Math.max(0, rows - 1) }).map((_, i) => (
        <Skeleton key={i} className="h-14 w-full" />
      ))}
    </div>
  );
}

export function LoadingTiles({ tiles = 4 }: { tiles?: number }) {
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4" aria-busy="true">
      {Array.from({ length: tiles }).map((_, i) => (
        <Skeleton key={i} className="h-24 w-full rounded-lg" label={i === 0 ? 'Loading' : undefined} />
      ))}
    </div>
  );
}

export function EmptyPanel({
  title,
  body,
  action,
}: {
  title: string;
  body?: string;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-start gap-3 rounded border border-dashed border-line-2 p-6">
      <p className="font-mono text-sm uppercase tracking-[0.1em] text-bone">{title}</p>
      {body ? <p className="max-w-prose text-sm text-muted">{body}</p> : null}
      {action}
    </div>
  );
}

/**
 * The error state. The backend may well be down — this is the screen an
 * operator sees then, so it says what failed and offers a retry rather than
 * an empty table that reads as "no orders".
 */
export function ErrorPanel({
  error,
  onRetry,
  what = 'load this screen',
}: {
  error: ApiErrorBody;
  onRetry?: () => void;
  what?: string;
}) {
  return (
    <div role="alert" className="rounded border border-line-2 bg-panel-2 p-4">
      <p className="font-mono text-2xs font-bold uppercase tracking-[0.12em] text-second">
        Could not {what}
      </p>
      <p className="mt-2 text-sm text-bone">{error.message}</p>
      <p className="mt-1 font-mono text-2xs uppercase text-dim">{error.code}</p>
      {error.fields ? (
        <ul className="mt-2 list-none space-y-1">
          {Object.entries(error.fields).map(([field, message]) => (
            <li key={field} className="font-mono text-xs text-second">
              {field}: {message}
            </li>
          ))}
        </ul>
      ) : null}
      {onRetry ? (
        <div className="mt-3">
          <Button variant="ghost" onClick={onRetry}>
            Try again
          </Button>
        </div>
      ) : null}
    </div>
  );
}

/** A one-line success or failure notice above a form. */
export function Notice({
  tone,
  children,
}: {
  tone: 'ok' | 'bad' | 'warn';
  children: ReactNode;
}) {
  return (
    <p
      role="status"
      className={cn(
        'rounded border px-3 py-2 font-mono text-xs',
        tone === 'ok' && 'border-accent text-accent',
        tone === 'bad' && 'border-second text-second',
        tone === 'warn' && 'border-line-2 text-muted',
      )}
    >
      {children}
    </p>
  );
}

/** Offset pagination, matching the `meta` block the API returns. */
export function Pager({
  page,
  totalPages,
  total,
  onPage,
  busy = false,
}: {
  page: number;
  totalPages: number;
  total?: number;
  onPage: (next: number) => void;
  busy?: boolean;
}) {
  if (totalPages <= 1) {
    return total === undefined ? null : (
      <p className="mt-3 font-mono text-2xs uppercase tracking-[0.1em] text-dim">{total} total</p>
    );
  }
  return (
    <nav aria-label="Pagination" className="mt-4 flex items-center justify-between gap-3">
      <Button variant="ghost" disabled={busy || page <= 1} onClick={() => onPage(page - 1)}>
        Previous
      </Button>
      <p className="font-mono text-2xs uppercase tracking-[0.1em] text-dim">
        Page {page} of {totalPages}
        {total === undefined ? '' : ` · ${total} total`}
      </p>
      <Button variant="ghost" disabled={busy || page >= totalPages} onClick={() => onPage(page + 1)}>
        Next
      </Button>
    </nav>
  );
}
