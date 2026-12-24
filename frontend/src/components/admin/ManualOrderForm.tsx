/**
 * The new-order form: an order the owner types in by hand, for sales that did
 * not come through checkout (an Instagram message, a neighbour, a reprint).
 *
 * One page, four panels. Catalogue lines are priced by the server, so the form
 * sends only a product, a colour and a quantity; the amount shown beside a
 * catalogue line is an estimate. A custom line carries the owner's own price.
 *
 * With `relatedTo` set, the customer, address and source are copied from the
 * original order and the new order is saved as a return, replacement or issue
 * linked to it. Replacement lines default to no charge, because the owner
 * decides what, if anything, to charge.
 */

'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { Button, Input, Select, buttonClasses } from '@/components/ui';
import { formatPaise } from '@/lib/money';
import { createOrder, getOrder, listOrderSources, listProducts } from '@/lib/admin-api';
import type {
  AdminOrderDetail,
  AdminProduct,
  ManualOrderLineWrite,
  ManualOrderWrite,
  OrderRelationKind,
} from '@/types/admin';
import type { ApiErrorBody } from '@/types';
import { ErrorPanel, LoadingRows, Notice, PageHeader, Panel } from './Chrome';
import { Checkbox, PaiseField, Textarea, rupeesToPaise } from './Field';

const SOURCE_PRESETS = ['website', 'instagram', 'whatsapp', 'referral', 'other'] as const;

const KIND_OPTIONS = [
  { value: 'replacement', label: 'Replacement' },
  { value: 'return', label: 'Return' },
  { value: 'issue', label: 'Other issue' },
];

const PAYMENT_OPTIONS = [
  { value: 'pending', label: 'Not paid yet' },
  { value: 'paid', label: 'Paid' },
];

interface LineDraft {
  key: number;
  mode: 'catalogue' | 'custom';
  productId: string;
  variantId: string;
  name: string;
  /** Rupees as typed. Custom lines only. */
  price: string;
  quantity: string;
  noCharge: boolean;
}

interface CustomerDraft {
  name: string;
  phone: string;
  email: string;
  addressLine1: string;
  addressLine2: string;
  city: string;
  state: string;
  pincode: string;
}

const EMPTY_CUSTOMER: CustomerDraft = {
  name: '',
  phone: '',
  email: '',
  addressLine1: '',
  addressLine2: '',
  city: '',
  state: '',
  pincode: '',
};

export function ManualOrderForm({ relatedTo }: { relatedTo?: string }) {
  const router = useRouter();

  const [original, setOriginal] = useState<AdminOrderDetail | null>(null);
  const [loadError, setLoadError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(Boolean(relatedTo));
  const [attempt, setAttempt] = useState(0);

  const [products, setProducts] = useState<AdminProduct[]>([]);
  const [productsError, setProductsError] = useState<string | null>(null);
  const [usedSources, setUsedSources] = useState<string[]>([]);

  const [customer, setCustomer] = useState<CustomerDraft>(EMPTY_CUSTOMER);
  const [lines, setLines] = useState<LineDraft[]>([]);
  const [nextKey, setNextKey] = useState(1);
  const [source, setSource] = useState('');
  const [kind, setKind] = useState<OrderRelationKind>('replacement');
  const [shipping, setShipping] = useState('0');
  const [paymentStatus, setPaymentStatus] = useState<'pending' | 'paid'>('pending');
  const [paymentRef, setPaymentRef] = useState('');
  const [adminNote, setAdminNote] = useState('');
  const [customerNote, setCustomerNote] = useState('');

  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<ApiErrorBody | null>(null);
  const [saving, setSaving] = useState(false);

  // The catalogue and the tags already in use. Neither blocks the form: a
  // custom line works without the catalogue, and a tag can be typed freely.
  useEffect(() => {
    let cancelled = false;
    void (async () => {
      const [prods, srcs] = await Promise.all([
        listProducts({ status: 'active', limit: 100 }),
        listOrderSources(),
      ]);
      if (cancelled) return;
      if (prods.ok) setProducts(prods.data);
      else setProductsError(prods.error.message);
      if (srcs.ok) setUsedSources(srcs.data.map((s) => s.source));
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  // Copy the customer and address from the order this one is linked to.
  useEffect(() => {
    if (!relatedTo) return;
    let cancelled = false;
    setLoading(true);
    setLoadError(null);
    void (async () => {
      const result = await getOrder(relatedTo);
      if (cancelled) return;
      setLoading(false);
      if (!result.ok) {
        setLoadError(result.error);
        return;
      }
      const o = result.data.order;
      setOriginal(o);
      setCustomer({
        name: o.customerName,
        phone: o.phone,
        email: o.email ?? '',
        addressLine1: o.addressLine1,
        addressLine2: o.addressLine2 ?? '',
        city: o.city ?? '',
        state: o.state,
        pincode: o.pincode,
      });
      setSource(o.source ?? '');
    })();
    return () => {
      cancelled = true;
    };
  }, [relatedTo, attempt]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  const suggestions = useMemo(
    () => Array.from(new Set<string>([...SOURCE_PRESETS, ...usedSources])),
    [usedSources],
  );

  const freeByDefault = Boolean(relatedTo) && kind === 'replacement';

  function addLine(mode: LineDraft['mode']) {
    setLines((prev) => [
      ...prev,
      {
        key: nextKey,
        mode,
        productId: '',
        variantId: '',
        name: '',
        price: freeByDefault ? '0' : '',
        quantity: '1',
        noCharge: freeByDefault,
      },
    ]);
    setNextKey((n) => n + 1);
  }

  function patchLine(key: number, patch: Partial<LineDraft>) {
    setLines((prev) => prev.map((l) => (l.key === key ? { ...l, ...patch } : l)));
  }

  function removeLine(key: number) {
    setLines((prev) => prev.filter((l) => l.key !== key));
  }

  function patchCustomer(patch: Partial<CustomerDraft>) {
    setCustomer((prev) => ({ ...prev, ...patch }));
  }

  function productOf(line: LineDraft): AdminProduct | undefined {
    return products.find((p) => p.id === line.productId);
  }

  /** What the catalogue says one unit costs. An estimate: the server decides. */
  function estimateUnit(line: LineDraft): number | null {
    const product = productOf(line);
    if (!product) return null;
    const variant = product.variants?.find((v) => v.id === line.variantId);
    return Math.max(0, product.pricePaise + (variant?.priceDeltaPaise ?? 0));
  }

  const quantityOf = (line: LineDraft) => Number.parseInt(line.quantity, 10);

  const shippingPaise = rupeesToPaise(shipping);
  const estimatedSubtotal = lines.reduce((sum, line) => {
    const qty = quantityOf(line);
    if (!Number.isFinite(qty) || qty < 1) return sum;
    if (line.mode === 'catalogue') {
      const unit = line.noCharge ? 0 : estimateUnit(line);
      return sum + (unit ?? 0) * qty;
    }
    return sum + (rupeesToPaise(line.price) ?? 0) * qty;
  }, 0);

  /** Client-side checks for what the server cannot say kindly. The server still decides. */
  function check(): Record<string, string> {
    const found: Record<string, string> = {};
    if (source.trim() === '') found.source = 'Choose where this order came from.';
    if (shippingPaise === null || shippingPaise < 0) {
      found.shippingPaise = 'Enter shipping in rupees, or 0 for free.';
    }
    if (lines.length === 0) found.items = 'Add at least one item.';
    lines.forEach((line, i) => {
      const qty = quantityOf(line);
      if (!Number.isInteger(qty) || qty < 1 || qty > 50) {
        found[`items.${i}.quantity`] = 'Quantity must be between 1 and 50.';
      }
      if (line.mode === 'catalogue') {
        const product = productOf(line);
        if (!product) found[`items.${i}.productId`] = 'Choose a product.';
        else if ((product.variants?.length ?? 0) > 0 && line.variantId === '') {
          found[`items.${i}.variantId`] = 'Choose a colour.';
        }
      } else {
        if (line.name.trim() === '') found[`items.${i}.name`] = 'Enter what this item is.';
        const price = rupeesToPaise(line.price);
        if (price === null || price < 0) {
          found[`items.${i}.unitPricePaise`] = 'Enter a price in rupees, or 0.';
        }
      }
    });
    if (paymentStatus === 'paid' && paymentRef.trim() === '') {
      found.paymentRef = 'Enter the UPI reference from your bank app.';
    }
    return found;
  }

  async function save() {
    setFormError(null);
    const found = check();
    setErrors(found);
    if (Object.keys(found).length > 0) return;

    const items: ManualOrderLineWrite[] = lines.map((line) =>
      line.mode === 'catalogue'
        ? {
            productId: line.productId,
            ...(line.variantId ? { variantId: line.variantId } : {}),
            ...(line.noCharge ? { noCharge: true } : {}),
            quantity: quantityOf(line),
          }
        : {
            name: line.name.trim(),
            unitPricePaise: rupeesToPaise(line.price) ?? 0,
            quantity: quantityOf(line),
          },
    );

    const body: ManualOrderWrite = {
      customer: {
        name: customer.name,
        phone: customer.phone,
        ...(customer.email.trim() ? { email: customer.email.trim() } : {}),
        addressLine1: customer.addressLine1,
        ...(customer.addressLine2.trim() ? { addressLine2: customer.addressLine2.trim() } : {}),
        city: customer.city,
        state: customer.state,
        pincode: customer.pincode,
      },
      items,
      source: source.trim(),
      shippingPaise: shippingPaise ?? 0,
      paymentStatus,
      ...(paymentStatus === 'paid' ? { paymentRef: paymentRef.trim() } : {}),
      ...(adminNote.trim() ? { adminNote: adminNote.trim() } : {}),
      ...(customerNote.trim() ? { customerNote: customerNote.trim() } : {}),
      ...(original ? { relatedOrderId: original.id, relationKind: kind } : {}),
    };

    setSaving(true);
    const result = await createOrder(body);
    setSaving(false);
    if (result.ok) {
      router.push(`/admin/orders/${result.data.order.id}`);
      return;
    }
    if (result.error.fields) setErrors(result.error.fields);
    setFormError(result.error);
  }

  const err = (key: string) => errors[key];

  return (
    <>
      <PageHeader
        title="New order"
        subtitle="For an order that did not come through checkout."
        actions={
          <Link
            href={original ? `/admin/orders/${original.id}` : '/admin/orders'}
            className={buttonClasses('quiet', 'md')}
          >
            Cancel
          </Link>
        }
      />

      {loading ? (
        <LoadingRows rows={6} />
      ) : loadError ? (
        <ErrorPanel error={loadError} what="load the original order" onRetry={retry} />
      ) : (
        <form
          className="flex max-w-3xl flex-col gap-4"
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            void save();
          }}
        >
          {original ? (
            <Panel>
              <p className="text-sm text-bone">
                Linked to{' '}
                <Link
                  href={`/admin/orders/${original.id}`}
                  className="font-mono font-bold text-accent underline-offset-4 hover:underline"
                >
                  {original.orderNumber}
                </Link>
                . The customer and address are copied from it.
              </p>
              <div className="mt-3 max-w-xs">
                <Select
                  id="relation-kind"
                  label="This order is a"
                  value={kind}
                  options={KIND_OPTIONS}
                  onChange={(e) => setKind(e.target.value as OrderRelationKind)}
                />
              </div>
            </Panel>
          ) : null}

          {formError ? (
            <Notice tone="bad">
              {formError.fields
                ? 'Some details need fixing. They are marked below.'
                : formError.message}
            </Notice>
          ) : null}

          <Panel title="Customer and address">
            <div className="grid gap-3 sm:grid-cols-2">
              <Input
                id="mo-name"
                label="Name"
                value={customer.name}
                error={err('name')}
                autoComplete="off"
                onChange={(e) => patchCustomer({ name: e.target.value })}
              />
              <Input
                id="mo-phone"
                label="Phone"
                type="tel"
                inputMode="tel"
                value={customer.phone}
                error={err('phone')}
                hint="10 digits. A +91 is fine."
                autoComplete="off"
                onChange={(e) => patchCustomer({ phone: e.target.value })}
              />
              <Input
                id="mo-email"
                label="Email (optional)"
                type="email"
                value={customer.email}
                error={err('email')}
                autoComplete="off"
                onChange={(e) => patchCustomer({ email: e.target.value })}
              />
              <div className="hidden sm:block" />
              <div className="sm:col-span-2">
                <Input
                  id="mo-address1"
                  label="Address"
                  value={customer.addressLine1}
                  error={err('addressLine1')}
                  autoComplete="off"
                  onChange={(e) => patchCustomer({ addressLine1: e.target.value })}
                />
              </div>
              <div className="sm:col-span-2">
                <Input
                  id="mo-address2"
                  label="Address line 2 (optional)"
                  value={customer.addressLine2}
                  autoComplete="off"
                  onChange={(e) => patchCustomer({ addressLine2: e.target.value })}
                />
              </div>
              <Input
                id="mo-city"
                label="City"
                value={customer.city}
                error={err('city')}
                autoComplete="off"
                onChange={(e) => patchCustomer({ city: e.target.value })}
              />
              <Input
                id="mo-state"
                label="State"
                value={customer.state}
                error={err('state')}
                autoComplete="off"
                onChange={(e) => patchCustomer({ state: e.target.value })}
              />
              <Input
                id="mo-pincode"
                label="Pincode"
                inputMode="numeric"
                value={customer.pincode}
                error={err('pincode')}
                autoComplete="off"
                onChange={(e) => patchCustomer({ pincode: e.target.value })}
              />
            </div>
          </Panel>

          <Panel
            title="Items"
            description="Catalogue items are priced by the catalogue. A custom item takes your price."
          >
            <div className="flex flex-col gap-4">
              {productsError ? (
                <Notice tone="warn">
                  The catalogue did not load ({productsError}). You can still add custom items.
                </Notice>
              ) : null}
              {err('items') ? <Notice tone="bad">{err('items')}</Notice> : null}

              {lines.map((line, i) => {
                const product = productOf(line);
                const unit = estimateUnit(line);
                const variants = product?.variants ?? [];
                return (
                  <fieldset
                    key={line.key}
                    className="rounded border border-line bg-panel-2 p-3"
                  >
                    <legend className="px-1 font-mono text-2xs font-bold uppercase text-dim">
                      Item {i + 1} · {line.mode === 'catalogue' ? 'catalogue' : 'custom'}
                    </legend>
                    <div className="grid gap-3 sm:grid-cols-2">
                      {line.mode === 'catalogue' ? (
                        <>
                          <Select
                            id={`mo-product-${line.key}`}
                            label="Product"
                            value={line.productId}
                            options={[
                              { value: '', label: 'Choose a product' },
                              ...products.map((p) => ({
                                value: p.id,
                                label: `${p.name} · ${formatPaise(p.pricePaise)}`,
                              })),
                            ]}
                            onChange={(e) =>
                              patchLine(line.key, { productId: e.target.value, variantId: '' })
                            }
                          />
                          {variants.length > 0 ? (
                            <Select
                              id={`mo-variant-${line.key}`}
                              label="Colour"
                              value={line.variantId}
                              options={[
                                { value: '', label: 'Choose a colour' },
                                ...variants.map((v) => ({
                                  value: v.id,
                                  label:
                                    v.colourName +
                                    (v.priceDeltaPaise
                                      ? ` (+${formatPaise(v.priceDeltaPaise)})`
                                      : ''),
                                })),
                              ]}
                              onChange={(e) => patchLine(line.key, { variantId: e.target.value })}
                            />
                          ) : (
                            <div className="hidden sm:block" />
                          )}
                          {err(`items.${i}.productId`) ? (
                            <p className="font-mono text-xs text-second sm:col-span-2">
                              {err(`items.${i}.productId`)}
                            </p>
                          ) : null}
                          {err(`items.${i}.variantId`) ? (
                            <p className="font-mono text-xs text-second sm:col-span-2">
                              {err(`items.${i}.variantId`)}
                            </p>
                          ) : null}
                        </>
                      ) : (
                        <>
                          <Input
                            id={`mo-name-${line.key}`}
                            label="What is it"
                            value={line.name}
                            error={err(`items.${i}.name`)}
                            autoComplete="off"
                            onChange={(e) => patchLine(line.key, { name: e.target.value })}
                          />
                          <PaiseField
                            id={`mo-price-${line.key}`}
                            label="Price each (₹)"
                            value={line.price}
                            error={err(`items.${i}.unitPricePaise`)}
                            onChange={(next) => patchLine(line.key, { price: next })}
                          />
                        </>
                      )}
                      <Input
                        id={`mo-qty-${line.key}`}
                        label="Quantity"
                        inputMode="numeric"
                        value={line.quantity}
                        error={err(`items.${i}.quantity`)}
                        onChange={(e) => patchLine(line.key, { quantity: e.target.value })}
                      />
                      {line.mode === 'catalogue' ? (
                        <div className="flex flex-col justify-end">
                          <Checkbox
                            id={`mo-free-${line.key}`}
                            label="No charge"
                            checked={line.noCharge}
                            onChange={(next) => patchLine(line.key, { noCharge: next })}
                            hint={
                              line.noCharge
                                ? 'This item will cost ₹0.'
                                : unit === null
                                  ? undefined
                                  : `Catalogue price about ${formatPaise(unit)} each.`
                            }
                          />
                        </div>
                      ) : null}
                    </div>
                    <div className="mt-2 flex justify-end">
                      <Button variant="quiet" onClick={() => removeLine(line.key)}>
                        Remove item {i + 1}
                      </Button>
                    </div>
                  </fieldset>
                );
              })}

              <div className="flex flex-wrap gap-2">
                <Button variant="ghost" onClick={() => addLine('catalogue')}>
                  Add catalogue item
                </Button>
                <Button variant="ghost" onClick={() => addLine('custom')}>
                  Add custom item
                </Button>
              </div>
            </div>
          </Panel>

          <Panel title="Source and payment">
            <div className="flex flex-col gap-4">
              <div className="flex flex-col gap-2">
                <Input
                  id="mo-source"
                  label="Where did this order come from"
                  list="mo-source-options"
                  value={source}
                  error={err('source')}
                  hint="Pick one, or type your own, like a neighbourhood group."
                  autoComplete="off"
                  onChange={(e) => setSource(e.target.value)}
                />
                <datalist id="mo-source-options">
                  {suggestions.map((s) => (
                    <option key={s} value={s} />
                  ))}
                </datalist>
                <div className="flex flex-wrap gap-2" role="group" aria-label="Common sources">
                  {SOURCE_PRESETS.map((preset) => (
                    <Button
                      key={preset}
                      variant={source.trim().toLowerCase() === preset ? 'primary' : 'ghost'}
                      aria-pressed={source.trim().toLowerCase() === preset}
                      className="capitalize"
                      onClick={() => setSource(preset)}
                    >
                      {preset}
                    </Button>
                  ))}
                </div>
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <PaiseField
                  id="mo-shipping"
                  label="Shipping (₹)"
                  value={shipping}
                  error={err('shippingPaise')}
                  placeholder="0"
                  onChange={setShipping}
                />
                <Select
                  id="mo-payment"
                  label="Payment"
                  value={paymentStatus}
                  options={PAYMENT_OPTIONS}
                  onChange={(e) => setPaymentStatus(e.target.value as 'pending' | 'paid')}
                />
              </div>
              {paymentStatus === 'paid' ? (
                <Input
                  id="mo-payment-ref"
                  label="Payment reference"
                  value={paymentRef}
                  error={err('paymentRef')}
                  hint="The UPI or bank reference you can see in your own bank app."
                  autoComplete="off"
                  onChange={(e) => setPaymentRef(e.target.value)}
                />
              ) : null}

              <p className="font-mono text-sm tabular-nums text-bone">
                Estimated total {formatPaise(estimatedSubtotal + (shippingPaise ?? 0))}
                <span className="ml-2 text-2xs uppercase text-dim">
                  catalogue prices are confirmed when you save
                </span>
              </p>
            </div>
          </Panel>

          <Panel title="Notes">
            <div className="flex flex-col gap-3">
              <Textarea
                id="mo-admin-note"
                label="Internal note (optional)"
                rows={2}
                value={adminNote}
                error={err('adminNote')}
                onChange={(e) => setAdminNote(e.target.value)}
              />
              <Textarea
                id="mo-customer-note"
                label="Customer note (optional)"
                rows={2}
                value={customerNote}
                error={err('customerNote')}
                onChange={(e) => setCustomerNote(e.target.value)}
              />
            </div>
          </Panel>

          <div className="flex flex-wrap gap-2">
            <Button type="submit" variant="primary" disabled={saving}>
              {saving ? 'Saving…' : 'Save order'}
            </Button>
          </div>
        </form>
      )}
    </>
  );
}
