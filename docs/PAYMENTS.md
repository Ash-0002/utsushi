# Payments

Two phases behind one checkout screen. Phase 1 ships on day one and costs
nothing. Phase 2 is wired but dormant until the Razorpay account is live.

---

## Phase 1 — WhatsApp handoff, manual UPI

```mermaid
sequenceDiagram
    participant C as Customer
    participant F as Checkout
    participant A as API
    participant W as WhatsApp
    participant P as Owner

    C->>F: submits delivery details
    F->>A: POST /orders {channel:"whatsapp", paymentMethod:"upi_manual"}
    A-->>F: 201 {orderNumber, totalPaise, whatsappUrl}
    F->>W: opens wa.me link, pre-filled
    C->>P: sends the message
    P->>C: replies with a UPI QR
    C->>P: pays
    P->>P: confirms in the banking app, NOT from a screenshot
    P->>A: PATCH /admin/orders/:id/payment {paymentStatus:"paid", paymentRef:"UPI ref"}
    P->>A: PATCH /admin/orders/:id/status {to:"queued"}
```

The order exists in the database before WhatsApp opens, so nothing is lost if
the customer closes the app.

**The one rule that matters:** payment is confirmed from the bank app or
statement, never from a screenshot the customer sends. Payment screenshots are
trivially forged and this is the most common fraud against small Indian D2C
sellers. The admin order screen says so next to the payment control.

Cost: ₹0. Trade-off: every order is handled by hand, and some customers who
wanted to pay immediately will not come back.

---

## Phase 2 — Razorpay

Switch when either is true: more than roughly ten orders a week, or customers
are visibly abandoning at the WhatsApp step.

```mermaid
sequenceDiagram
    participant C as Customer
    participant F as Checkout
    participant A as API
    participant R as Razorpay

    F->>A: POST /orders {channel:"web", paymentMethod:"razorpay"}
    A-->>F: 201 {orderNumber, totalPaise}
    F->>A: POST /payments/razorpay/order {orderNumber}
    A->>R: Orders.Create(amount=total_paise, receipt=orderNumber)
    R-->>A: razorpay_order_id
    A-->>F: {razorpayOrderId, keyId}
    F->>R: opens Razorpay Checkout
    C->>R: pays by UPI / card / netbanking
    R-->>F: handler fires (do NOT trust this alone)
    R->>A: POST /payments/razorpay/webhook  (payment.captured)
    A->>A: verify X-Razorpay-Signature (HMAC-SHA256, webhook secret)
    A->>A: mark paid, write order_events
    F->>A: GET /orders/:n?phone= (poll until paid)
```

**Correctness rules**

1. The webhook is the source of truth. The browser handler is a hint; a
   malicious client can call it without paying.
2. Verify `X-Razorpay-Signature` on every webhook before reading the body.
   Unverified → `400`, and do not log the body.
3. The webhook is idempotent: keyed on `razorpay_payment_id`, a repeat delivery
   is a no-op. Razorpay retries, so this is not optional.
4. The amount in the webhook is compared against `orders.total_paise`. A
   mismatch marks the order for review and does **not** mark it paid.
5. Amounts are in paise throughout — Razorpay's unit is already paise, which is
   exactly why the database stores paise.

**Cost:** 2% platform fee plus 18% GST on that fee, so 2.36% of each payment,
on UPI as well as cards. No setup or annual fee on the standard plan.

**Activation needs:** KYC documents and a live website carrying shipping,
returns, privacy and terms pages — which is why those four pages are P1 in the
build plan rather than an afterthought.

---

## Cash on delivery

Supported as `payment_method = 'cod'` from phase 2. Not offered on made-to-order
items above a threshold, because a refused COD parcel on a bespoke print is a
total loss. The threshold lives in settings.

---

## Refunds

Manual in both phases. A refund sets `payment_status = 'refunded'` and writes an
`order_events` row with the reason. No automated refund API call — at this
volume a human decision per refund is correct, and the Razorpay dashboard does
the transfer.
