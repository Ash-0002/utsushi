'use client';

import Link from 'next/link';
import { use, useEffect, useState } from 'react';
import { formatPaise } from '@/lib/money';
import { Skeleton, buttonClasses } from '@/components/ui';
import { UpiPayment } from '@/components/storefront/UpiPayment';
import { PayUOrderStatus, type PayReturn } from '@/components/storefront/PayUOrderStatus';
import type { CreatedOrder } from '@/types';

/**
 * Dev-only sample order, so the payment block can be worked on without
 * placing a real order first. Guarded on NODE_ENV, so the string never
 * reaches a production bundle.
 */
const DEMO_ORDER: CreatedOrder = {
  orderNumber: 'DEMO',
  status: 'received',
  paymentStatus: 'pending',
  subtotalPaise: 139800,
  shippingPaise: 9900,
  totalPaise: 149700,
  dispatchBy: null,
  items: [
    {
      id: 'demo-1',
      productName: 'Desk pen cup',
      colour: 'slate',
      unitPricePaise: 69900,
      quantity: 2,
      lineTotalPaise: 139800,
    },
  ],
  whatsappUrl: '',
  upiUri: 'upi://pay?pa=demo@okaxis&pn=Utsushi&am=1497.00&cu=INR&tn=DEMO&tr=DEMO',
};

/**
 * One job on this page: get the money paid. Everything that used to sit
 * around the QR — a three-step progress bar, a four-stage "what happens
 * next" timeline, a request for a photo — pushed the one thing a buyer has
 * to do below the fold on a phone. The order summary is still here, folded
 * shut, because almost nobody re-reads it and anybody who wants it can open
 * it in one tap.
 */
export default function OrderPlacedPage(
  { params }: { params: Promise<{ orderNumber: string }> },
) {
  const { orderNumber } = use(params);
  const [order, setOrder] = useState<CreatedOrder | null>(null);
  const [ready, setReady] = useState(false);
  // What PayU's redirect put in ?pay=. Read here rather than with
  // useSearchParams so the page needs no Suspense boundary.
  const [payResult, setPayResult] = useState<PayReturn>(null);

  useEffect(() => {
    const pay = new URLSearchParams(window.location.search).get('pay');
    if (pay === 'success' || pay === 'failed' || pay === 'pending' || pay === 'unverified') {
      setPayResult(pay);
    }
    try {
      const raw = sessionStorage.getItem(`uts_order_${orderNumber}`);
      if (raw) {
        setOrder(JSON.parse(raw) as CreatedOrder);
      } else if (process.env.NODE_ENV === 'development' && orderNumber === 'DEMO') {
        setOrder(DEMO_ORDER);
      }
    } catch {
      /* A browser with storage blocked still gets the tracking link below. */
    }
    setReady(true);
  }, [orderNumber]);

  if (!ready) {
    return (
      <div className="uts-container uts-section">
        <Skeleton className="mx-auto h-12 w-72" />
      </div>
    );
  }

  // An order paid through PayU has its own page. Manual UPI orders, and every
  // order placed before PayU existed, carry on to the QR below unchanged.
  if (order?.paymentMethod === 'payu' || payResult !== null) {
    return (
      <div className="uts-container uts-section">
        <PayUOrderStatus
          orderNumber={orderNumber}
          totalPaise={order?.totalPaise}
          result={payResult}
        />
      </div>
    );
  }

  return (
    <div className="uts-container uts-section">
      <div className="mx-auto max-w-[520px]">
        <p className="text-center font-mono text-2xs uppercase tracking-[0.2em] text-accent">
          {'// Payment pending'}
        </p>

        {order ? (
          <h1 className="mt-4 text-center text-4xl font-bold leading-tight text-bone sm:text-5xl">
            Pay {formatPaise(order.totalPaise)}
          </h1>
        ) : (
          <h1 className="mt-4 text-center text-4xl font-bold leading-tight text-bone sm:text-5xl">
            Order {orderNumber}
          </h1>
        )}

        <p className="mt-4 text-center text-base leading-relaxed text-muted">
          Scan with any UPI app. It goes on the printer once the money lands, and we message you
          when it does.
        </p>

        <p className="mt-5 text-center font-mono text-2xs uppercase tracking-[0.14em] text-dim">
          Order {orderNumber}
        </p>

        {order ? (
          <>
            <div className="mt-7">
              <UpiPayment
                upiUri={order.upiUri}
                totalPaise={order.totalPaise}
                orderNumber={orderNumber}
                whatsappUrl={order.whatsappUrl}
              />
            </div>

            <details className="mt-4 rounded-lg border border-line bg-panel px-5 py-4">
              <summary className="flex cursor-pointer items-center justify-between gap-3 text-sm font-semibold text-bone marker:content-none">
                {order.items.length} {order.items.length === 1 ? 'item' : 'items'} ·{' '}
                {formatPaise(order.totalPaise)}
                <span className="font-mono text-2xs uppercase tracking-[0.1em] text-dim">
                  View order
                </span>
              </summary>

              <ul className="mt-4 divide-y divide-line border-t border-line">
                {order.items.map((item, i) => (
                  <li
                    key={item.id ?? `${item.productName}-${i}`}
                    className="flex gap-3 py-3 text-sm"
                  >
                    <span className="font-mono text-xs text-dim">{item.quantity}&times;</span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-bone">{item.productName}</span>
                      {item.colour ? (
                        <span className="block font-mono text-2xs uppercase text-dim">
                          {item.colour}
                        </span>
                      ) : null}
                    </span>
                    <span className="font-mono text-xs text-bone">
                      {formatPaise(item.lineTotalPaise)}
                    </span>
                  </li>
                ))}
              </ul>

              <div className="space-y-2 border-t border-line pt-3 text-sm">
                <div className="flex justify-between text-muted">
                  <span>Subtotal</span>
                  <span className="font-mono text-bone">{formatPaise(order.subtotalPaise)}</span>
                </div>
                {order.discountPaise ? (
                  <div className="flex justify-between text-muted">
                    <span>Discount{order.promoCode ? ` (${order.promoCode})` : ''}</span>
                    <span className="font-mono text-bone">
                      &minus;{formatPaise(order.discountPaise)}
                    </span>
                  </div>
                ) : null}
                <div className="flex justify-between text-muted">
                  <span>Shipping</span>
                  <span className="font-mono text-bone">
                    {order.shippingPaise === 0 ? 'Free' : formatPaise(order.shippingPaise)}
                  </span>
                </div>
              </div>
            </details>
          </>
        ) : (
          <section className="mt-7 rounded-lg border border-line bg-panel px-5 py-4 text-sm leading-relaxed text-muted">
            The payment details for this order are not on this device. Open{' '}
            <Link href="/track" className="text-accent underline underline-offset-4">
              tracking
            </Link>{' '}
            with your order number and phone to see them.
          </section>
        )}

        <p className="mt-6 text-center text-sm leading-relaxed text-muted">
          Paid already, or something looks wrong?
          {order?.whatsappUrl ? (
            <>
              <br />
              <a
                href={order.whatsappUrl}
                className="font-semibold text-accent underline underline-offset-4"
                target="_blank"
                rel="noopener noreferrer"
              >
                Message us on WhatsApp
              </a>
            </>
          ) : (
            <>
              {' '}
              <Link href="/track" className="font-semibold text-accent underline underline-offset-4">
                Track this order
              </Link>
            </>
          )}
        </p>

        <div className="mt-8 flex justify-center">
          <Link href="/shop" className={buttonClasses('ghost')}>
            Keep browsing
          </Link>
        </div>
      </div>
    </div>
  );
}
