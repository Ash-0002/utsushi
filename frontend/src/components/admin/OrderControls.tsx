/**
 * The two controls on the order detail screen.
 *
 * Status: only the transitions ARCHITECTURE.md §6 allows are rendered, so the
 * operator is never offered a button the API would answer with 409. If a 409
 * comes back anyway the order moved elsewhere, and the control says so.
 *
 * Payment: marking money received is a manual act in phase 1 — a UPI transfer
 * confirmed by eye. The warning next to it is not decoration. A forged payment
 * screenshot is the most common fraud against small sellers here, and the only
 * defence is checking the bank app itself.
 */

'use client';

import { useState } from 'react';
import { Button, Input } from '@/components/ui';
import { recheckOrderPayment, setOrderPayment, setOrderStatus } from '@/lib/admin-api';
import { formatPaise } from '@/lib/money';
import type { AdminOrderDetail, AdminOrderEnvelope } from '@/types/admin';
import type { ApiErrorBody, OrderStatus, PaymentStatus } from '@/types';
import { Notice, Panel, OrderStatusPill, PaymentStatusPill } from './Chrome';
import { ConfirmButton } from './ConfirmButton';
import { formatWhen, isDestructiveTransition, nextStatuses, transitionLabel } from './order-state';

export function OrderStatusControl({
  order,
  allowed,
  onUpdated,
}: {
  order: AdminOrderDetail;
  /**
   * The legal moves as the server reported them, or null when it did not
   * say. Null is not the same as an empty array: empty means this status is
   * terminal, null means we have to work it out ourselves.
   */
  allowed: OrderStatus[] | null;
  onUpdated: (next: AdminOrderEnvelope) => void;
}) {
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState<OrderStatus | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [done, setDone] = useState<string | null>(null);

  /*
   * The server's list, not nextStatuses(order.status). A second state
   * machine here would be a second thing to keep in step with
   * ARCHITECTURE.md §6, and the admin screen is exactly where being out of
   * step shows up as a button that 409s.
   */
  const options = allowed ?? nextStatuses(order.status);

  async function move(to: OrderStatus) {
    setBusy(to);
    setError(null);
    setDone(null);
    const result = await setOrderStatus(order.id, { to, note: note.trim() || undefined });
    setBusy(null);
    if (result.ok) {
      setNote('');
      setDone(`Moved to ${to}.`);
      onUpdated(result.data);
      return;
    }
    setError(result.error);
  }

  return (
    <Panel title="Status" description="Every move writes a row in the timeline.">
      <div className="flex flex-col gap-4">
        <p className="flex items-center gap-2 text-sm text-muted">
          Now:
          <OrderStatusPill status={order.status} />
        </p>

        {error ? (
          <Notice tone="bad">
            {error.code === 'CONFLICT'
              ? `${error.message} Reload the order — it changed somewhere else.`
              : error.message}
          </Notice>
        ) : null}
        {done ? <Notice tone="ok">{done}</Notice> : null}

        {options.length === 0 ? (
          <p className="font-mono text-xs uppercase tracking-[0.1em] text-dim">
            {order.status} is final. Nothing more to move.
          </p>
        ) : (
          <>
            <Input
              id="status-note"
              label="Note for the timeline"
              placeholder="Optional. Why this moved."
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
            <div className="flex flex-wrap gap-2">
              {options.map((to) =>
                isDestructiveTransition(to) ? (
                  <ConfirmButton
                    key={to}
                    label={transitionLabel(order.status, to)}
                    confirmLabel="Yes, cancel it"
                    question="Cancel this order?"
                    disabled={busy !== null}
                    onConfirm={() => void move(to)}
                  />
                ) : (
                  <Button
                    key={to}
                    variant={to === 'queued' && order.status === 'received' ? 'primary' : 'ghost'}
                    disabled={busy !== null}
                    onClick={() => void move(to)}
                  >
                    {busy === to ? 'Saving…' : transitionLabel(order.status, to)}
                  </Button>
                ),
              )}
            </div>
          </>
        )}
      </div>
    </Panel>
  );
}

export function OrderPaymentControl({
  order,
  onUpdated,
}: {
  order: AdminOrderDetail;
  onUpdated: (next: AdminOrderEnvelope) => void;
}) {
  const [reference, setReference] = useState(order.paymentRef ?? '');
  const [refError, setRefError] = useState<string | undefined>(undefined);
  const [busy, setBusy] = useState<PaymentStatus | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [done, setDone] = useState<string | null>(null);

  async function mark(paymentStatus: PaymentStatus) {
    if (paymentStatus === 'paid' && reference.trim() === '') {
      setRefError('Enter the UPI or bank reference you can see in your own bank app.');
      return;
    }
    setRefError(undefined);
    setBusy(paymentStatus);
    setError(null);
    setDone(null);
    const result = await setOrderPayment(order.id, {
      paymentStatus,
      paymentRef: reference.trim() || undefined,
    });
    setBusy(null);
    if (result.ok) {
      setDone(`Payment marked ${paymentStatus}.`);
      onUpdated(result.data);
      return;
    }
    setError(result.error);
  }

  return (
    <Panel
      title="Payment"
      description={
        order.paymentMethod === 'payu'
          ? 'Paid online through PayU.'
          : 'A manual UPI transfer, confirmed by hand.'
      }
    >
      <div className="flex flex-col gap-4">
        <p className="flex items-center gap-2 text-sm text-muted">
          Now:
          <PaymentStatusPill status={order.paymentStatus} />
        </p>

        {order.paymentMethod === 'payu' ? (
          <PayUAttempts order={order} onUpdated={onUpdated} />
        ) : null}

        <p
          role="note"
          className="rounded border border-second bg-panel-2 px-3 py-2 text-sm text-bone"
        >
          <strong className="font-mono text-2xs font-bold uppercase tracking-[0.12em] text-second">
            Check the bank, not the chat
          </strong>
          <span className="mt-1 block">
            Confirm the money in your bank app, never from a screenshot the customer sent.
          </span>
        </p>

        {error ? <Notice tone="bad">{error.message}</Notice> : null}
        {done ? <Notice tone="ok">{done}</Notice> : null}

        <Input
          id="payment-ref"
          label="Payment reference"
          placeholder="UPI UTR or bank reference"
          hint="The reference as it appears in your bank statement."
          value={reference}
          error={refError}
          onChange={(e) => setReference(e.target.value)}
        />

        <div className="flex flex-wrap gap-2">
          <ConfirmButton
            label={busy === 'paid' ? 'Saving…' : 'Mark paid'}
            confirmLabel="Money is in my bank"
            question="Seen it in the bank app?"
            variant="primary"
            disabled={busy !== null || order.paymentStatus === 'paid'}
            onConfirm={() => void mark('paid')}
          />
          <ConfirmButton
            label="Mark refunded"
            confirmLabel="Yes, refunded"
            question="Money sent back?"
            disabled={busy !== null || order.paymentStatus === 'refunded'}
            onConfirm={() => void mark('refunded')}
          />
          <ConfirmButton
            label="Mark failed"
            confirmLabel="Yes, failed"
            question="Payment failed?"
            disabled={busy !== null || order.paymentStatus === 'failed'}
            onConfirm={() => void mark('failed')}
          />
          {order.paymentStatus !== 'pending' ? (
            <Button
              variant="quiet"
              disabled={busy !== null}
              onClick={() => void mark('pending')}
            >
              Back to pending
            </Button>
          ) : null}
        </div>
      </div>
    </Panel>
  );
}

const ATTEMPT_LABEL: Record<string, string> = {
  pending: 'Waiting for PayU',
  success: 'Paid',
  failure: 'Failed',
};

/**
 * PayU's side of an online order: each attempt, and the button that asks
 * PayU again. PayU normally tells us by itself within seconds; the button is
 * for the day it does not.
 */
function PayUAttempts({
  order,
  onUpdated,
}: {
  order: AdminOrderDetail;
  onUpdated: (next: AdminOrderEnvelope) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [done, setDone] = useState<string | null>(null);
  const attempts = order.payments ?? [];
  const settled = order.paymentStatus === 'paid';

  async function recheck() {
    setBusy(true);
    setError(null);
    setDone(null);
    const result = await recheckOrderPayment(order.id);
    setBusy(false);
    if (result.ok) {
      setDone(
        result.data.order.paymentStatus === 'paid'
          ? 'PayU confirms this order is paid.'
          : 'Checked with PayU. Nothing new to report.',
      );
      onUpdated(result.data);
      return;
    }
    setError(result.error);
  }

  return (
    <div className="flex flex-col gap-3 rounded border border-line bg-panel-2 px-3 py-3">
      <p className="font-mono text-2xs font-bold uppercase tracking-[0.12em] text-muted">
        PayU attempts
      </p>

      {attempts.length === 0 ? (
        <p className="text-sm text-muted">The customer has not been sent to PayU yet.</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {attempts.map((a) => (
            <li key={a.id} className="text-sm">
              <span className="font-semibold text-bone">{ATTEMPT_LABEL[a.status] ?? a.status}</span>
              <span className="ml-2 font-mono text-xs text-muted">{formatPaise(a.amountPaise)}</span>
              <span className="ml-2 font-mono text-2xs text-dim">{formatWhen(a.createdAt)}</span>
              {a.bankRef || a.providerRef ? (
                <span className="mt-0.5 block font-mono text-2xs text-dim">
                  {a.bankRef ? `Bank ref ${a.bankRef}` : ''}
                  {a.bankRef && a.providerRef ? ' · ' : ''}
                  {a.providerRef ? `PayU id ${a.providerRef}` : ''}
                </span>
              ) : null}
              {a.errorMessage ? (
                <span className="mt-0.5 block text-xs text-second">{a.errorMessage}</span>
              ) : null}
            </li>
          ))}
        </ul>
      )}

      {error ? <Notice tone="bad">{error.message}</Notice> : null}
      {done ? <Notice tone="ok">{done}</Notice> : null}

      {!settled && attempts.length > 0 ? (
        <div>
          <Button variant="ghost" disabled={busy} onClick={() => void recheck()}>
            {busy ? 'Asking PayU…' : 'Re-check with PayU'}
          </Button>
          <p className="mt-2 text-xs text-dim">
            Use this if a customer says they paid and the order still says pending. If PayU shows
            the payment, the order is marked paid and queued for you.
          </p>
        </div>
      ) : null}
    </div>
  );
}

/** The audit log from order_events, newest first. */
export function OrderTimeline({ events }: { events: AdminOrderDetail['events'] }) {
  if (!events || events.length === 0) {
    return (
      <p className="font-mono text-xs uppercase tracking-[0.1em] text-dim">
        No events recorded yet.
      </p>
    );
  }
  const newestFirst = [...events].sort(
    (a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt),
  );
  return (
    <ol className="flex flex-col gap-0">
      {newestFirst.map((event, index) => (
        <li
          key={`${event.createdAt}-${event.toStatus}-${index}`}
          className="border-l border-line pl-4 pb-4 last:pb-0"
        >
          <p className="font-mono text-xs uppercase tracking-[0.1em] text-bone">
            {event.fromStatus ? `${event.fromStatus} → ` : ''}
            {event.toStatus}
          </p>
          <p className="font-mono text-2xs text-dim">{formatWhen(event.createdAt)}</p>
          {event.note ? <p className="mt-1 text-sm text-muted">{event.note}</p> : null}
        </li>
      ))}
    </ol>
  );
}
