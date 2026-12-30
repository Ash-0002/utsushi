'use client';

import Link from 'next/link';
import { useCallback, useEffect, useState } from 'react';
import { startPayUPayment, trackOrder } from '@/lib/api-client';
import { formatPaise } from '@/lib/money';
import { recallPhone, redirectToPayU, rememberPhone } from '@/lib/payu';
import { isPhone, normalisePhone } from '@/lib/validation';
import { Button, Input, buttonClasses } from '@/components/ui';
import type { PaymentStatus } from '@/types';

/** What PayU's return redirect put in `?pay=`. Only a hint: the order decides. */
export type PayReturn = 'success' | 'failed' | 'pending' | 'unverified' | null;

type View = 'paid' | 'failed' | 'confirming' | 'unpaid';

/**
 * The order page for an order paid through PayU.
 *
 * The address bar says what PayU reported, but anyone can type `?pay=success`,
 * so it is only used to choose the wording until the order itself has been
 * read. Once the phone is known the order's own payment status is the truth,
 * and a payment that never happened can never show as paid here.
 */
export function PayUOrderStatus({
  orderNumber,
  totalPaise,
  result,
}: {
  orderNumber: string;
  totalPaise?: number;
  result: PayReturn;
}) {
  const [phone, setPhone] = useState('');
  const [phoneError, setPhoneError] = useState<string | null>(null);
  const [status, setStatus] = useState<PaymentStatus | null>(null);
  const [total, setTotal] = useState<number | undefined>(totalPaise);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);

  const check = useCallback(
    async (number: string) => {
      setBusy(true);
      setMessage(null);
      const res = await trackOrder(orderNumber, number);
      setBusy(false);
      if (res.ok) {
        setStatus(res.data.paymentStatus);
        setTotal(res.data.totalPaise);
        rememberPhone(orderNumber, number);
        return true;
      }
      setMessage(
        res.error.code === 'NOT_FOUND'
          ? 'That phone number does not match this order.'
          : 'We could not check just now. Try again in a moment.',
      );
      return false;
    },
    [orderNumber],
  );

  useEffect(() => {
    const known = recallPhone(orderNumber);
    if (!known) return;
    setPhone(known);
    void check(known);
  }, [orderNumber, check]);

  const usablePhone = useCallback((): string | null => {
    const trimmed = phone.trim();
    if (!isPhone(normalisePhone(trimmed))) {
      setPhoneError('Enter the phone number you ordered with.');
      return null;
    }
    setPhoneError(null);
    return trimmed;
  }, [phone]);

  const onCheck = useCallback(async () => {
    const p = usablePhone();
    if (p) await check(p);
  }, [check, usablePhone]);

  const onPay = useCallback(async () => {
    const p = usablePhone();
    if (!p) return;
    setBusy(true);
    setMessage(null);
    const started = await startPayUPayment(orderNumber, p);
    if (started.ok && redirectToPayU(started.data)) {
      rememberPhone(orderNumber, p);
      return; // the browser is leaving for PayU
    }
    setBusy(false);
    setMessage(
      started.ok
        ? 'We could not open the payment page. Try again.'
        : started.error.code === 'CONFLICT'
          ? 'This order is already paid. Check its status instead.'
          : started.error.message,
    );
  }, [orderNumber, usablePhone]);

  // The order, once read, overrides the address bar.
  let view: View;
  if (status === 'paid') view = 'paid';
  else if (status === 'failed') view = 'failed';
  else if (status === 'pending' && (result === 'pending' || result === 'unverified'))
    view = 'confirming';
  else if (status === 'pending') view = 'unpaid';
  else if (result === 'success') view = 'paid';
  else if (result === 'failed') view = 'failed';
  else if (result === 'pending' || result === 'unverified') view = 'confirming';
  else view = 'unpaid';

  const needsPhone = view !== 'paid' && recallPhone(orderNumber) === '' && status === null;

  const heading: Record<View, string> = {
    paid: 'Payment received',
    failed: 'The payment did not go through',
    confirming: 'Confirming your payment',
    unpaid: total ? `Pay ${formatPaise(total)}` : `Order ${orderNumber}`,
  };
  const eyebrow: Record<View, string> = {
    paid: '// Order confirmed',
    failed: '// Payment failed',
    confirming: '// One moment',
    unpaid: '// Payment pending',
  };
  const body: Record<View, string> = {
    paid: 'Your order is in the print queue. We will message you on WhatsApp as it moves along.',
    failed:
      'Your order is saved. If any money left your account, your bank normally returns it within a few working days. You can try again below.',
    confirming:
      'Your bank has not told us the result yet. This can take a minute. Please do not pay again until you have checked the status.',
    unpaid: 'Pay with any UPI app. It goes on the printer once the payment lands.',
  };

  return (
    <div className="mx-auto max-w-[520px]">
      <p className="text-center font-mono text-2xs uppercase tracking-[0.2em] text-accent">
        {eyebrow[view]}
      </p>
      <h1
        className="mt-4 text-center text-4xl font-bold leading-tight text-bone sm:text-5xl"
        aria-live="polite"
      >
        {heading[view]}
      </h1>
      <p className="mt-4 text-center text-base leading-relaxed text-muted">{body[view]}</p>
      <p className="mt-5 text-center font-mono text-2xs uppercase tracking-[0.14em] text-dim">
        Order {orderNumber}
        {view === 'paid' && total ? ` · ${formatPaise(total)}` : ''}
      </p>

      {view !== 'paid' ? (
        <section className="mt-7 grid gap-4 rounded-lg border border-line bg-panel px-5 py-5">
          {needsPhone || phoneError ? (
            <Input
              id="pay-phone"
              label="Phone you ordered with"
              value={phone}
              onChange={(e) => {
                setPhone(e.target.value);
                setPhoneError(null);
              }}
              inputMode="tel"
              autoComplete="tel"
              hint="We use it to find your order."
              error={phoneError ?? undefined}
            />
          ) : null}

          {view === 'confirming' ? (
            <>
              <Button
                type="button"
                variant="primary"
                disabled={busy}
                onClick={() => void onCheck()}
              >
                {busy ? 'CHECKING…' : 'CHECK PAYMENT STATUS'}
              </Button>
              <button
                type="button"
                disabled={busy}
                onClick={() => void onPay()}
                className="text-xs text-dim underline underline-offset-4"
              >
                Not charged? Pay again
              </button>
            </>
          ) : (
            <Button type="button" variant="primary" disabled={busy} onClick={() => void onPay()}>
              {busy
                ? 'OPENING PAYMENT…'
                : view === 'failed'
                  ? 'TRY UPI PAYMENT AGAIN'
                  : 'PAY WITH UPI'}
            </Button>
          )}

          {message ? (
            <p role="alert" className="text-xs text-second">
              {message}
            </p>
          ) : null}
        </section>
      ) : null}

      <div className="mt-8 flex flex-wrap justify-center gap-3">
        <Link href="/track" className={buttonClasses(view === 'paid' ? 'primary' : 'ghost')}>
          Track this order
        </Link>
        <Link href="/shop" className={buttonClasses('ghost')}>
          Keep browsing
        </Link>
      </div>
    </div>
  );
}
