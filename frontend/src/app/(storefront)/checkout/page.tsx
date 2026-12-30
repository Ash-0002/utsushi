'use client';

import { useRouter } from 'next/navigation';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { createOrder, getProductsByIds, previewPromo, startPayUPayment } from '@/lib/api-client';
import { redirectToPayU, rememberPhone } from '@/lib/payu';
import { freeShippingProgress, getShopConfig } from '@/lib/shop-config';
import type { ShopConfig } from '@/types/shop-config';
import { EMPTY_CART, readCart, subscribeCart, writeCart } from '@/lib/cart';
import { formatPaise, linePaise, sumPaise, unitPaise } from '@/lib/money';
import { validateCheckout, type CheckoutFields, type FieldErrors } from '@/lib/validation';
import { EmptyState } from '@/components/storefront';
import { Button, Input, Skeleton } from '@/components/ui';
import type { ApiErrorBody, Cart, Product, PromoPreview, Variant } from '@/types';

const EMPTY_FIELDS: CheckoutFields = {
  name: '', phone: '', email: '', addressLine1: '', addressLine2: '',
  city: '', state: '', pincode: '', note: '',
};

interface PricedLine {
  key: string;
  quantity: number;
  product: Product;
  variant: Variant;
  unitPaise: number;
  linePaise: number;
}

export default function CheckoutPage() {
  const router = useRouter();
  const [cart, setCart] = useState<Cart>(EMPTY_CART);
  const [products, setProducts] = useState<Product[] | null>(null);
  const [fields, setFields] = useState<CheckoutFields>(EMPTY_FIELDS);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [formError, setFormError] = useState<ApiErrorBody | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [ready, setReady] = useState(false);

  // Online payment is offered only when the server says it is switched on.
  // Until the answer arrives (or if it never does) checkout is the manual
  // UPI flow, exactly as it was.
  const [shopConfig, setShopConfig] = useState<ShopConfig | null>(null);
  const [payOnline, setPayOnline] = useState(true);
  const onlineAvailable = shopConfig?.onlinePayment === true;

  // A promo code is checked with the server before it is shown as applied,
  // and checked again, from scratch, when the order is placed. What is held
  // here is only what to display.
  const [promoInput, setPromoInput] = useState('');
  const [promo, setPromo] = useState<PromoPreview | null>(null);
  const [promoError, setPromoError] = useState<string | null>(null);
  const [promoBusy, setPromoBusy] = useState(false);

  /*
   * One key per cart, held for the life of the page. Retrying after a network
   * failure reuses it, so a flaky connection cannot produce two orders.
   */
  const [idempotencyKey] = useState(() =>
    typeof crypto !== 'undefined' && 'randomUUID' in crypto
      ? crypto.randomUUID()
      : `uts-${Date.now()}-${Math.random().toString(36).slice(2)}`,
  );

  useEffect(() => {
    setCart(readCart());
    setReady(true);
    return subscribeCart(setCart);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void getShopConfig(controller.signal).then((config) => {
      if (!controller.signal.aborted) setShopConfig(config);
    });
    return () => controller.abort();
  }, []);

  const online = onlineAvailable && payOnline;

  const idKey = useMemo(
    () => [...new Set(cart.lines.map((l) => l.productId))].sort().join(','),
    [cart.lines],
  );

  useEffect(() => {
    if (!ready) return;
    if (!idKey) {
      setProducts([]);
      return;
    }
    let cancelled = false;
    void (async () => {
      const result = await getProductsByIds(idKey.split(','));
      if (cancelled) return;
      if (result.ok) setProducts(result.data);
      else {
        setProducts([]);
        setFormError(result.error);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [idKey, ready]);

  // Prices come from the catalogue every time; the cart stores none.
  const lines = useMemo<PricedLine[]>(() => {
    if (!products) return [];
    const byId = new Map(products.map((p) => [p.id, p]));
    const out: PricedLine[] = [];
    for (const line of cart.lines) {
      const product = byId.get(line.productId);
      if (!product) continue;
      const variant = product.variants.find((v) => v.id === line.variantId);
      if (!variant) continue;
      const unit = unitPaise(product.pricePaise, variant.priceDeltaPaise);
      out.push({
        key: `${line.productId}:${line.variantId}`,
        quantity: line.quantity,
        product,
        variant,
        unitPaise: unit,
        linePaise: linePaise(unit, line.quantity),
      });
    }
    return out;
  }, [cart.lines, products]);

  const subtotal = useMemo(() => sumPaise(lines.map((l) => l.linePaise)), [lines]);
  const longestLead = useMemo(
    () => lines.reduce((max, l) => Math.max(max, l.product.leadTimeDays), 0),
    [lines],
  );

  /*
   * What the customer will be asked to pay. When paying online the amount is
   * shown on this page and then appears on PayU, so the two must agree: this
   * is the server's own rule (order_service.go) applied to the same numbers.
   * It is a display only; the server prices the order again and PayU is sent
   * the server's figure.
   */
  const discountPaise = promo?.discountPaise ?? 0;
  const shippingPaise = useMemo(() => {
    if (!shopConfig) return null;
    const progress = freeShippingProgress(subtotal - discountPaise, shopConfig);
    return progress?.qualifies ? 0 : shopConfig.flatShippingPaise;
  }, [discountPaise, shopConfig, subtotal]);
  const totalPaise = shippingPaise === null ? null : subtotal - discountPaise + shippingPaise;

  // A saving worked out for one basket does not carry over to another.
  useEffect(() => {
    setPromo(null);
  }, [subtotal]);

  const applyPromo = useCallback(async () => {
    const code = promoInput.trim();
    if (!code) {
      setPromoError('Type a code first.');
      return;
    }
    setPromoBusy(true);
    setPromoError(null);
    const phone = fields.phone.replace(/\D/g, '');
    const result = await previewPromo({
      code,
      subtotalPaise: subtotal,
      ...(phone.length >= 10 ? { phone: fields.phone.trim() } : {}),
    });
    setPromoBusy(false);
    if (result.ok) {
      setPromo(result.data);
      setPromoInput(result.data.code);
      return;
    }
    setPromo(null);
    setPromoError(result.error.fields?.promoCode ?? result.error.message);
  }, [fields.phone, promoInput, subtotal]);

  const set = useCallback(
    (key: keyof CheckoutFields) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      const value = e.target.value;
      setFields((prev) => ({ ...prev, [key]: value }));
      setErrors((prev) => (prev[key] ? { ...prev, [key]: undefined } : prev));
    },
    [],
  );

  const onSubmit = useCallback(
    async (e: React.FormEvent) => {
      e.preventDefault();
      setFormError(null);

      const found = validateCheckout(fields);
      if (online) {
        // PayU sends the receipt here and will not take a payment without
        // it, and refuses an address over 50 characters.
        const email = fields.email.trim();
        if (!email) found.email = 'Enter your email to pay online.';
        else if (email.length > 50) found.email = 'Use an email of 50 characters or fewer to pay online.';
      }
      if (lines.length === 0) found.items = 'Your cart is empty.';
      setErrors(found);
      // A code typed but never applied would be dropped without a word, and the
      // customer would find out on the payment page. Say so here instead.
      if (promoInput.trim() && !promo) {
        setPromoError('Press Apply to use this code, or clear the box.');
        document.getElementById('co-promo')?.focus();
        return;
      }
      if (Object.keys(found).length > 0) {
        const first = Object.keys(found)[0];
        if (first && first !== 'items') {
          document.getElementById(`co-${first.toLowerCase()}`)?.focus();
        }
        return;
      }

      setSubmitting(true);
      const result = await createOrder(
        {
          customer: {
            name: fields.name.trim(),
            phone: fields.phone.trim(),
            email: fields.email.trim() || undefined,
            addressLine1: fields.addressLine1.trim(),
            addressLine2: fields.addressLine2.trim() || undefined,
            city: fields.city.trim(),
            state: fields.state.trim(),
            pincode: fields.pincode.trim(),
          },
          items: cart.lines.map((l) => ({
            productId: l.productId,
            variantId: l.variantId,
            quantity: l.quantity,
          })),
          note: fields.note.trim() || undefined,
          channel: online ? 'web' : 'whatsapp',
          ...(online ? { paymentMethod: 'payu' as const } : {}),
          ...(promo ? { promoCode: promo.code } : {}),
        },
        idempotencyKey,
      );

      if (!result.ok) {
        setSubmitting(false);
        if (result.error.fields) {
          // Server field keys look like items.0.variantId; surface those at
          // the top rather than attaching them to an input that does not exist.
          const mapped: FieldErrors = {};
          for (const [k, v] of Object.entries(result.error.fields)) {
            if (k === 'promoCode') {
              // The code stopped being usable between Apply and Place order.
              setPromo(null);
              setPromoError(v);
            } else if (k in EMPTY_FIELDS) mapped[k as keyof CheckoutFields] = v;
            else mapped.items = v;
          }
          setErrors(mapped);
        }
        setFormError(result.error);
        return;
      }

      /*
       * The order is already in the database, so nothing here can lose it.
       *
       * This deliberately does NOT redirect to WhatsApp. An earlier version
       * did, and it broke the desktop path badly: `wa.me` on a desktop opens
       * WhatsApp Web, which shows a QR-login screen to anyone not already
       * signed in there. The customer landed on a login wall for an
       * unrelated product, never saw the confirmation page, and never saw how
       * to pay. Worse, it raced `router.push` above, so whether they ever
       * reached the confirmation page at all came down to timing.
       *
       * The confirmation page now carries the payment QR and deep link, which
       * is what the customer actually needs next, and offers WhatsApp as a
       * link they can choose. The owner still gets the order: it is in the
       * admin list the moment this request returns, not when a message
       * arrives.
       */
      try {
        sessionStorage.setItem(`uts_order_${result.data.orderNumber}`, JSON.stringify(result.data));
      } catch {
        /* a full or disabled sessionStorage must not block the order */
      }
      writeCart(EMPTY_CART);
      rememberPhone(result.data.orderNumber, fields.phone.trim());

      if (online) {
        // The order is saved either way. If PayU cannot be started the
        // customer lands on the order page, which has a "pay" button to try
        // again, so a failure here costs a click and not the order.
        const started = await startPayUPayment(result.data.orderNumber, fields.phone.trim());
        if (started.ok && redirectToPayU(started.data)) return;
      }
      setSubmitting(false);
      router.push(`/order/${result.data.orderNumber}`);
    },
    [cart.lines, fields, idempotencyKey, lines.length, online, promo, promoInput, router],
  );

  if (!ready || products === null) {
    return (
      <div className="uts-container uts-section">
        <Skeleton className="h-10 w-56" />
        <div className="mt-8 grid gap-4">
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
        </div>
      </div>
    );
  }

  if (lines.length === 0) {
    return (
      <div className="uts-container uts-section">
        <h1 className="font-mono text-sm tracking-widest text-dim">CHECKOUT</h1>
        <EmptyState
          title="There is nothing to check out"
          body="Your cart is empty. Have a look at what is on the printer this week."
          action={{ href: '/shop', label: 'Browse the shop' }}
        />
      </div>
    );
  }

  return (
    <div className="uts-container uts-section">
      <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">Checkout</h1>
      <ol className="mt-4 flex flex-wrap items-center gap-3 font-mono text-[11px] tracking-widest text-dim">
        <li className="text-accent">01 CART</li>
        <li aria-hidden="true" className="h-px w-7 bg-line-2" />
        <li className="text-accent">02 DELIVERY</li>
        <li aria-hidden="true" className="h-px w-7 bg-line" />
        <li>03 CONFIRMED</li>
      </ol>

      <form onSubmit={onSubmit} noValidate className="mt-10 grid gap-8 lg:grid-cols-[minmax(0,1fr)_340px]">
        <section className="rounded-lg border border-line bg-panel">
          <h2 className="border-b border-line px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
            WHERE IS IT GOING
          </h2>
          <div className="grid gap-4 p-5 sm:grid-cols-2">
            <Input id="co-name" label="Full name" value={fields.name}
              onChange={set('name')} autoComplete="name" error={errors.name} />
            <Input id="co-phone" label="WhatsApp number" value={fields.phone}
              onChange={set('phone')} inputMode="tel" autoComplete="tel"
              hint="We send order updates here." error={errors.phone} />
            <div className="sm:col-span-2">
              <Input id="co-address1" label="Address" value={fields.addressLine1}
                onChange={set('addressLine1')} autoComplete="address-line1"
                error={errors.addressLine1} />
            </div>
            <div className="sm:col-span-2">
              <Input id="co-address2" label="Flat, floor, landmark (optional)"
                value={fields.addressLine2} onChange={set('addressLine2')}
                autoComplete="address-line2" />
            </div>
            <Input id="co-pincode" label="Pincode" value={fields.pincode}
              onChange={set('pincode')} inputMode="numeric" autoComplete="postal-code"
              error={errors.pincode} />
            <Input id="co-city" label="City" value={fields.city}
              onChange={set('city')} autoComplete="address-level2" error={errors.city} />
            <Input id="co-state" label="State" value={fields.state}
              onChange={set('state')} autoComplete="address-level1" error={errors.state} />
            <Input id="co-email" label={online ? 'Email' : 'Email (optional)'} value={fields.email}
              onChange={set('email')} type="email" autoComplete="email"
              hint={online ? 'PayU sends your receipt here.' : undefined} error={errors.email} />
            <div className="flex flex-col gap-2 sm:col-span-2">
              <label htmlFor="co-note" className="font-mono text-2xs font-bold uppercase text-muted">
                Anything we should know (optional)
              </label>
              <textarea
                id="co-note"
                value={fields.note}
                onChange={set('note')}
                rows={2}
                className="w-full rounded border border-line-2 bg-panel px-3 py-2 text-sm text-bone outline-none focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
              />
            </div>
          </div>
        </section>

        {onlineAvailable ? (
          <fieldset className="rounded-lg border border-line bg-panel lg:col-start-1">
            <legend className="sr-only">How would you like to pay</legend>
            <h2 className="border-b border-line px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
              HOW YOU PAY
            </h2>
            <div className="grid gap-3 p-5">
              <label className="flex cursor-pointer items-start gap-3 text-sm">
                <input
                  type="radio"
                  name="co-pay"
                  checked={payOnline}
                  onChange={() => setPayOnline(true)}
                  className="mt-1"
                />
                <span>
                  <span className="block font-semibold text-bone">Pay now with UPI</span>
                  <span className="block text-xs leading-relaxed text-muted">
                    Opens your UPI app. Your order is confirmed the moment the payment lands.
                  </span>
                </span>
              </label>
              <label className="flex cursor-pointer items-start gap-3 text-sm">
                <input
                  type="radio"
                  name="co-pay"
                  checked={!payOnline}
                  onChange={() => setPayOnline(false)}
                  className="mt-1"
                />
                <span>
                  <span className="block font-semibold text-bone">Order on WhatsApp, pay by UPI QR</span>
                  <span className="block text-xs leading-relaxed text-muted">
                    You scan a QR on the next page, and we confirm the payment by hand.
                  </span>
                </span>
              </label>
            </div>
          </fieldset>
        ) : null}

        <aside
          className={`grid content-start gap-4 lg:col-start-2 lg:row-start-1 ${
            onlineAvailable ? 'lg:row-span-2' : ''
          }`}
        >
          <section className="rounded-lg border border-line bg-panel">
            <h2 className="border-b border-line px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
              ORDER
            </h2>
            <ul className="divide-y divide-line">
              {lines.map((l) => (
                <li key={l.key} className="flex gap-3 px-5 py-3 text-sm">
                  <span className="font-mono text-xs text-dim">{l.quantity}&times;</span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate">{l.product.name}</span>
                    <span className="block font-mono text-[10px] tracking-wide text-dim">
                      {l.variant.colourName.toUpperCase()}
                    </span>
                  </span>
                  <span className="font-mono text-xs">{formatPaise(l.linePaise)}</span>
                </li>
              ))}
            </ul>
            <div className="space-y-2 border-t border-line px-5 py-4 text-sm">
              <div className="flex items-baseline justify-between">
                <span className="text-muted">Subtotal</span>
                <span className="font-mono text-bone">{formatPaise(subtotal)}</span>
              </div>
              {promo ? (
                <div className="flex items-baseline justify-between">
                  <span className="text-muted">Discount ({promo.code})</span>
                  <span className="font-mono text-bone">&minus;{formatPaise(promo.discountPaise)}</span>
                </div>
              ) : null}
              {online && shippingPaise !== null && totalPaise !== null ? (
                <>
                  <div className="flex items-baseline justify-between">
                    <span className="text-muted">Shipping</span>
                    <span className="font-mono text-bone">
                      {shippingPaise === 0 ? 'Free' : formatPaise(shippingPaise)}
                    </span>
                  </div>
                  <div className="flex items-baseline justify-between border-t border-line pt-2">
                    <span className="font-semibold text-bone">You pay</span>
                    <span className="font-mono text-bone">{formatPaise(totalPaise)}</span>
                  </div>
                </>
              ) : (
                <div className="flex items-baseline justify-between">
                  <span className="text-muted">Shipping</span>
                  <span className="text-xs text-dim">confirmed on WhatsApp</span>
                </div>
              )}
            </div>
          </section>

          <section className="rounded-lg border border-line bg-panel px-5 py-4">
            <label htmlFor="co-promo" className="font-mono text-2xs font-bold uppercase text-muted">
              Promo code (optional)
            </label>
            <div className="mt-2 flex gap-2">
              <input
                id="co-promo"
                value={promoInput}
                onChange={(e) => {
                  setPromoInput(e.target.value.toUpperCase());
                  setPromoError(null);
                  if (promo) setPromo(null);
                }}
                onKeyDown={(e) => {
                  // Enter here means "apply", not "place the order".
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    void applyPromo();
                  }
                }}
                autoComplete="off"
                autoCapitalize="characters"
                spellCheck={false}
                aria-describedby="co-promo-msg"
                className="min-h-tap w-full min-w-0 rounded border border-line-2 bg-panel px-3 py-2 font-mono text-sm uppercase text-bone outline-none focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
              />
              <Button
                type="button"
                variant="ghost"
                disabled={promoBusy || promoInput.trim() === ''}
                onClick={() => void applyPromo()}
              >
                {promoBusy ? 'Checking…' : 'Apply'}
              </Button>
            </div>
            <p
              id="co-promo-msg"
              role={promoError ? 'alert' : 'status'}
              className={`mt-2 text-xs ${promoError ? 'text-second' : 'text-dim'}`}
            >
              {promoError ?? promo?.message ?? ''}
            </p>
          </section>

          <p className="rounded border border-line border-l-2 border-l-accent bg-panel px-4 py-3 text-xs leading-relaxed text-muted">
            Longest print in this order:{' '}
            {longestLead > 0 ? `${longestLead} ${longestLead === 1 ? 'day' : 'days'}` : 'made to order'}.
            Everything ships together in one parcel.
          </p>

          {errors.items ? (
            <p role="alert" className="rounded border border-line bg-panel px-4 py-3 text-xs text-bone">
              {errors.items}
            </p>
          ) : null}

          {formError && !formError.fields ? (
            <p
              role="alert"
              className={
                formError.code === 'ORDERS_CLOSED'
                  ? 'rounded border border-warn/50 bg-panel px-4 py-3 text-xs leading-relaxed text-bone'
                  : 'rounded border border-line bg-panel px-4 py-3 text-xs text-bone'
              }
            >
              {formError.message}
              {formError.code === 'ORDERS_CLOSED' ? (
                <span className="mt-1 block text-dim">
                  Your cart is saved. Come back and it will still be here.
                </span>
              ) : null}
            </p>
          ) : null}

          {/* A paused shop will refuse every retry, so the button goes away
              rather than inviting the customer to hit the same wall again. */}
          {formError?.code === 'ORDERS_CLOSED' ? null : (
            <Button type="submit" variant="primary" disabled={submitting} className="h-14 w-full">
              {submitting
                ? online
                  ? 'TAKING YOU TO PAYMENT…'
                  : 'PLACING ORDER…'
                : online
                  ? 'PLACE ORDER AND PAY \u2192'
                  : 'PLACE ORDER \u2192'}
            </Button>
          )}

          <p className="text-xs leading-relaxed text-dim">
            {online
              ? 'You pay on PayU’s secure page, then come straight back here. Nothing goes on the printer until the payment lands.'
              : 'The next page shows a UPI QR and the exact amount. Nothing is charged here, and nothing goes on the printer until the transfer lands.'}
          </p>
        </aside>
      </form>
    </div>
  );
}
