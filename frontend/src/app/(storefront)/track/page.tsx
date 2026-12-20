'use client';

import Link from 'next/link';
import { useCallback, useState } from 'react';
import { trackOrder } from '@/lib/api-client';
import { formatPaise } from '@/lib/money';
import { inRange, isPhone, normalisePhone } from '@/lib/validation';
import { whatsappLink } from '@/lib/site';
import { Badge, Button, Input, Skeleton, buttonClasses } from '@/components/ui';
import type { BadgeTone } from '@/components/ui';
import type { ApiErrorBody, OrderEvent, OrderStatus, TrackedOrder } from '@/types';

/**
 * A wrong phone number returns 404 by design, exactly as an unknown order
 * number does — so this page must say the same thing for both. It never
 * hints that the order number exists, because that would turn the endpoint
 * into an order-number oracle.
 */
const NOT_FOUND_MESSAGE =
  'We could not find that order. Check the number and the phone you ordered with.';

const STATUS_LABEL: Record<OrderStatus, string> = {
  received: 'Order received',
  queued: 'In the print queue',
  printing: 'On the printer',
  packed: 'Packed',
  shipped: 'Dispatched',
  delivered: 'Delivered',
  cancelled: 'Cancelled',
};

/** Lime = done, cyan = in progress, outline = waiting, muted = cancelled. */
const STATUS_TONE: Record<OrderStatus, BadgeTone> = {
  received: 'outline',
  queued: 'outline',
  printing: 'second',
  packed: 'second',
  shipped: 'second',
  delivered: 'accent',
  cancelled: 'muted',
};

function statusLabel(status: string): string {
  return STATUS_LABEL[status as OrderStatus] ?? status.replace(/_/g, ' ');
}

function statusTone(status: string): BadgeTone {
  return STATUS_TONE[status as OrderStatus] ?? 'outline';
}

function formatMoment(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleString('en-IN', {
    day: 'numeric',
    month: 'short',
    hour: 'numeric',
    minute: '2-digit',
  });
}

/** dispatchBy is a plain date, so it gets no clock time. */
function formatDay(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleDateString('en-IN', { day: 'numeric', month: 'short' });
}

type View =
  | { kind: 'idle' }
  | { kind: 'loading' }
  | { kind: 'found'; order: TrackedOrder }
  | { kind: 'missing' }
  | { kind: 'error'; error: ApiErrorBody };

export default function TrackPage() {
  const [orderNumber, setOrderNumber] = useState('');
  const [phone, setPhone] = useState('');
  const [errors, setErrors] = useState<{ orderNumber?: string; phone?: string }>({});
  const [view, setView] = useState<View>({ kind: 'idle' });

  const onSubmit = useCallback(
    async (e: React.FormEvent) => {
      e.preventDefault();

      const found: { orderNumber?: string; phone?: string } = {};
      if (!inRange(orderNumber, 3, 32)) {
        found.orderNumber = 'Enter the order number from your WhatsApp message.';
      }
      if (!isPhone(normalisePhone(phone))) {
        found.phone = 'Enter the 10-digit number you ordered with.';
      }
      setErrors(found);
      if (Object.keys(found).length > 0) {
        setView({ kind: 'idle' });
        return;
      }

      setView({ kind: 'loading' });
      const result = await trackOrder(
        orderNumber.trim().toUpperCase(),
        normalisePhone(phone),
      );

      if (result.ok) {
        setView({ kind: 'found', order: result.data });
        return;
      }
      // 404 covers both "no such order" and "that is not the phone on it".
      if (result.error.code === 'NOT_FOUND') {
        setView({ kind: 'missing' });
        return;
      }
      setView({ kind: 'error', error: result.error });
    },
    [orderNumber, phone],
  );

  const wa = whatsappLink('Hi, I am trying to track an Utsushi order.');

  return (
    <div className="uts-container uts-section">
      <p className="font-mono text-2xs uppercase tracking-[0.2em] text-dim">Track</p>
      <h1 className="mt-3 text-3xl font-bold text-bone md:text-4xl">Where is my print?</h1>
      <p className="mt-3 max-w-[56ch] text-sm text-muted">
        Your order number is in the WhatsApp message we sent when the order went on the queue. It
        looks like <span className="font-mono text-bone">UTS-00041</span>. There is no account and
        no password.
      </p>

      <div className="mt-10 grid gap-10 lg:grid-cols-[360px_minmax(0,1fr)]">
        <form onSubmit={onSubmit} noValidate className="grid content-start gap-4">
          <Input
            id="tr-order"
            label="Order number"
            value={orderNumber}
            onChange={(e) => {
              setOrderNumber(e.target.value);
              setErrors((prev) => (prev.orderNumber ? { ...prev, orderNumber: undefined } : prev));
            }}
            autoComplete="off"
            spellCheck={false}
            placeholder="UTS-00041"
            error={errors.orderNumber}
          />
          <Input
            id="tr-phone"
            label="WhatsApp number"
            value={phone}
            onChange={(e) => {
              setPhone(e.target.value);
              setErrors((prev) => (prev.phone ? { ...prev, phone: undefined } : prev));
            }}
            inputMode="tel"
            autoComplete="tel"
            placeholder="9876543210"
            hint="The number on the order. We check it before showing anything."
            error={errors.phone}
          />
          <Button type="submit" variant="primary" size="lg" block disabled={view.kind === 'loading'}>
            {view.kind === 'loading' ? 'LOOKING…' : 'FIND MY ORDER'}
          </Button>
          {wa ? (
            <p className="text-xs leading-relaxed text-dim">
              Lost the number?{' '}
              <a href={wa} rel="noopener noreferrer" className="text-accent underline underline-offset-4">
                Message us on WhatsApp
              </a>{' '}
              and we will look it up.
            </p>
          ) : null}
        </form>

        <div aria-live="polite" className="min-w-0">
          {view.kind === 'idle' ? (
            <div className="rounded-lg border border-dashed border-line-2 bg-band px-6 py-12 text-center">
              <h2 className="font-mono text-sm font-bold uppercase tracking-[0.1em] text-bone">
                Nothing to show yet
              </h2>
              <p className="mx-auto mt-3 max-w-[48ch] text-sm text-muted">
                Enter the order number and the phone you ordered with, and the print queue will
                show where your object is.
              </p>
            </div>
          ) : null}

          {view.kind === 'loading' ? (
            <div aria-busy="true" className="space-y-3">
              <Skeleton className="h-10 w-56" label="Looking up your order" />
              <Skeleton className="h-40 w-full rounded-lg" />
              <Skeleton className="h-28 w-full rounded-lg" />
            </div>
          ) : null}

          {view.kind === 'missing' ? (
            <div className="rounded-lg border border-line bg-panel px-6 py-10 text-center">
              <h2 className="font-mono text-sm font-bold uppercase tracking-[0.1em] text-bone">
                Not found
              </h2>
              <p className="mx-auto mt-3 max-w-[48ch] text-sm text-muted">{NOT_FOUND_MESSAGE}</p>
              {wa ? (
                <div className="mt-6">
                  <a href={wa} rel="noopener noreferrer" className={buttonClasses('ghost')}>
                    Ask us on WhatsApp
                  </a>
                </div>
              ) : null}
            </div>
          ) : null}

          {view.kind === 'error' ? (
            <div role="alert" className="rounded-lg border border-line bg-panel px-6 py-10 text-center">
              <h2 className="font-mono text-sm font-bold uppercase tracking-[0.1em] text-bone">
                That did not go through
              </h2>
              <p className="mx-auto mt-3 max-w-[48ch] text-sm text-muted">{view.error.message}</p>
              <div className="mt-6 flex flex-wrap items-center justify-center gap-3">
                <Button variant="ghost" onClick={() => setView({ kind: 'idle' })}>
                  Try again
                </Button>
                {wa ? (
                  <a href={wa} rel="noopener noreferrer" className={buttonClasses('ghost')}>
                    WhatsApp us
                  </a>
                ) : null}
              </div>
            </div>
          ) : null}

          {view.kind === 'found' ? <OrderPanel order={view.order} /> : null}
        </div>
      </div>
    </div>
  );
}

function OrderPanel({ order }: { order: TrackedOrder }) {
  const events = [...(order.events ?? [])].sort(
    (a, b) => new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime(),
  );

  return (
    <div className="grid gap-4">
      <section className="rounded-lg border border-line bg-panel p-5">
        <div className="flex flex-wrap items-baseline justify-between gap-3">
          <p className="font-mono text-2xl font-bold tracking-wide text-bone">
            {order.orderNumber}
          </p>
          <Badge tone={statusTone(order.status)}>{statusLabel(order.status)}</Badge>
        </div>
        <p className="mt-3 text-sm text-muted">
          {order.customerName}
          {' · placed '}
          {formatMoment(order.createdAt)}
          {order.dispatchBy ? ` · dispatch by ${formatDay(order.dispatchBy)}` : ''}
        </p>
      </section>

      <section className="rounded-lg border border-line">
        <h2 className="border-b border-line bg-panel px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
          THE QUEUE SO FAR
        </h2>
        {events.length > 0 ? (
          <ol className="px-5 py-6">
            {events.map((event, index) => (
              <TimelineRow
                key={`${event.toStatus}-${event.createdAt}-${index}`}
                event={event}
                current={index === events.length - 1}
                last={index === events.length - 1}
              />
            ))}
          </ol>
        ) : (
          <p className="px-5 py-6 text-sm text-muted">
            This order has no timeline entries yet. It sits at{' '}
            <span className="text-bone">{statusLabel(order.status).toLowerCase()}</span>.
          </p>
        )}
      </section>

      <section className="rounded-lg border border-line bg-panel">
        <h2 className="border-b border-line px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
          IN THIS ORDER
        </h2>
        <ul className="divide-y divide-line">
          {order.items.map((item, index) => (
            <li key={item.id ?? `${item.productName}-${index}`} className="flex gap-3 px-5 py-3 text-sm">
              <span className="font-mono text-xs text-dim">{item.quantity}&times;</span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-bone">{item.productName}</span>
                {item.colour || item.material ? (
                  <span className="block font-mono text-[10px] tracking-wide text-dim">
                    {[item.colour, item.material].filter(Boolean).join(' · ').toUpperCase()}
                  </span>
                ) : null}
              </span>
              <span className="font-mono text-xs text-bone">{formatPaise(item.lineTotalPaise)}</span>
            </li>
          ))}
        </ul>
        <div className="space-y-2 border-t border-line px-5 py-4 text-sm">
          <div className="flex items-baseline justify-between">
            <span className="text-muted">Subtotal</span>
            <span className="font-mono text-bone">{formatPaise(order.subtotalPaise)}</span>
          </div>
          {order.discountPaise ? (
            <div className="flex items-baseline justify-between">
              <span className="text-muted">
                Discount{order.promoCode ? ` (${order.promoCode})` : ''}
              </span>
              <span className="font-mono text-bone">&minus;{formatPaise(order.discountPaise)}</span>
            </div>
          ) : null}
          <div className="flex items-baseline justify-between">
            <span className="text-muted">Shipping</span>
            <span className="font-mono text-bone">{formatPaise(order.shippingPaise)}</span>
          </div>
          <div className="flex items-baseline justify-between border-t border-line pt-3">
            <span className="font-semibold text-bone">Total</span>
            <span className="font-mono text-xl font-bold text-accent">
              {formatPaise(order.totalPaise)}
            </span>
          </div>
          <p className="pt-1 font-mono text-2xs uppercase text-dim">
            Payment {order.paymentStatus}
          </p>
        </div>
      </section>

      <p className="text-xs leading-relaxed text-dim">
        Delivery address and email are not shown here on purpose: this page needs only an order
        number and a phone, so it shows only what is safe to show. Anything else, ask on WhatsApp.{' '}
        <Link href="/policies/shipping" className="text-accent underline underline-offset-4">
          How shipping works
        </Link>
        .
      </p>
    </div>
  );
}

/** One dot on the vertical line, with the hairline continuing past it. */
function TimelineRow({
  event,
  current,
  last,
}: {
  event: OrderEvent;
  current: boolean;
  last: boolean;
}) {
  return (
    <li className="relative flex gap-4 pb-6 last:pb-0">
      {!last ? (
        <span aria-hidden="true" className="absolute left-[5px] top-4 h-full w-px bg-line" />
      ) : null}
      <span
        aria-hidden="true"
        className={
          current
            ? 'relative mt-1.5 h-3 w-3 shrink-0 rounded-full bg-accent'
            : 'relative mt-1.5 h-3 w-3 shrink-0 rounded-full border-2 border-line-2 bg-void'
        }
      />
      <span className="min-w-0">
        <span className={current ? 'block font-semibold text-bone' : 'block font-semibold text-muted'}>
          {statusLabel(event.toStatus)}
        </span>
        <span className="mt-0.5 block font-mono text-[10px] uppercase tracking-widest text-dim">
          {formatMoment(event.createdAt)}
        </span>
        {event.note ? <span className="mt-1 block text-sm text-muted">{event.note}</span> : null}
      </span>
    </li>
  );
}
