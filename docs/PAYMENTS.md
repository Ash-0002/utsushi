# Payments

Three ways to pay behind one checkout screen. The manual UPI QR (phase 1)
ships on day one and costs nothing. PayU (below) adds automatic UPI
confirmation and is dormant until PayU keys are set. Razorpay (phase 2) is a
stub that nothing calls.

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

## Online UPI through PayU

Switched on by setting `PAYU_KEY` and `PAYU_SALT`. With them empty nothing
changes: checkout offers only the manual QR above. When on, checkout offers
"Pay now with UPI" and the customer's order is confirmed by PayU's server, not
by anyone looking at a bank app.

```mermaid
sequenceDiagram
    participant C as Customer
    participant F as Checkout
    participant A as API
    participant U as PayU

    F->>A: POST /orders {paymentMethod:"payu", channel:"web"}
    A-->>F: 201 {orderNumber}   (no owner alert yet)
    F->>A: POST /payments/payu/start {orderNumber, phone}
    A->>A: new attempt row (txnid, amount from the order)
    A-->>F: {action, fields}  (signed with the salt)
    F->>U: browser POSTs the form to PayU
    C->>U: pays in a UPI app
    U-->>C: POST to /payments/payu/return (signed)
    C->>A: the browser carries it
    A->>A: check the signature (or ask PayU, if it fails)
    A->>A: mark paid and queued, one transaction
    A-->>C: 303 to /order/<n>?pay=success
    A-->>Owner: "Paid: order X" email
    U->>A: POST /payments/payu/webhook (a nudge)
```

**What is trusted, and what is not**

1. **The amount** comes from the database. The browser sends an order number
   and a phone, nothing about money.
2. **A result is believed only with PayU's signature** (sha512 over the fields
   and the secret salt), or after the server has asked PayU's own
   `verify_payment` endpoint about that one transaction. A "success" in the
   customer's browser without either changes nothing. The tests prove this by
   breaking the check and watching them fail.
3. **The webhook is a nudge.** The server reads only the transaction id and then
   asks PayU. A forged webhook cannot mark anything paid.
4. **The amount PayU took must equal the amount asked.** A mismatch is not marked
   paid; the owner is emailed "Check payment".
5. **Repeats are harmless.** The browser return, the webhook and the admin
   re-check can all arrive at once; the attempt row is locked, so the first one
   settles it and the rest change nothing and send no second email.
6. **A failure never undoes a success.** A late failure for an old attempt leaves
   a paid order paid.
7. **Paid twice** (two tabs, two attempts) is flagged to the owner to refund from
   PayU's dashboard. The order is untouched.
8. **Owner-only warnings stay off the customer's page.** `order_events` is visible
   on public tracking, so warnings live on the `payment_attempts` row, which only
   the admin screen reads.

A paid order moves `received` to `queued` by itself: paid is what "queued" means.
The owner is emailed when an online order is **paid**, not when it is placed, since
most unpaid online orders are an abandoned PayU page.

**The salt** is a password: it signs requests and checks responses. It lives only
in `backend/.env` locally and in the Render dashboard when deployed, is never
sent to the browser, never logged, and never in an error message. If it leaks,
regenerate it in PayU's dashboard and update both places.

### Cost, honestly

"Free for UPI" is partly true and partly not yet known:

- PayU's pricing page lists no setup fee and no annual fee, and does not state a
  UPI rate: it says pricing varies by business and volume. Cards, netbanking and
  wallets are listed at 2% (plus GST).
- India's zero-MDR rule for UPI ended on 15 October 2026. Payments of ₹2,000 or
  less still carry no government MDR; above ₹2,000 a 0.4% MDR (capped at ₹300) is
  permitted. Small merchants receiving up to ₹1 lakh a month through UPI QR are
  exempt.
- **What PayU charges your account for UPI is set at onboarding.** Ask PayU for it
  in writing before going live, including settlement time and GST.
- The manual QR flow remains truly free. PayU buys automatic confirmation, not a
  lower price.

### Test mode first (no KYC needed)

1. Create a PayU test account and copy the **test** key and salt.
2. Put them in `backend/.env` as `PAYU_KEY` and `PAYU_SALT`; leave `PAYU_MODE=test`.
   Never commit that file.
3. Run the API and the site, add a product to the cart, choose "Pay now with UPI".
4. On PayU's test page use the UPI id `anything@payu` to succeed. Try cancelling
   too: the order should show "payment did not go through" with a retry button.
5. Check the admin order: the PayU attempts panel shows the attempt, and the
   order is paid and queued.
6. In PayU's dashboard, set the webhook URL to
   `https://<your site>/api/v1/payments/payu/webhook` for Test (and later Live).
   Orders still complete without it (the return redirect does the work); the
   webhook covers a customer who closes the tab before coming back.

### Going live

PayU needs your business details and KYC approval, then live key and salt.
Set `PAYU_KEY`, `PAYU_SALT` (typed into Render yourself), `PAYU_MODE=live`
and `PUBLIC_SITE_URL` to the site's https address, then redeploy. The server
refuses to start in live mode on an http address.

If a customer says they paid and the order says pending, open the order in the
admin panel and press **Re-check with PayU**.

---

## Phase 2 — Razorpay

This phase is not built and nothing calls it: the config values exist and no
route is registered. PayU above took its place for UPI. The section is kept as
the design if cards, netbanking or COD are wanted later.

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
