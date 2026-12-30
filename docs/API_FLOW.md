# API

Base URL `/api/v1`. JSON in, JSON out, UTF-8.

Every endpoint below exists because a named screen calls it. There are no
speculative endpoints.

---

## Response envelope

Success:

```json
{ "data": { }, "meta": { } }
```

`meta` appears only on paginated collections.

Failure — always this shape, never a bare string:

```json
{
  "error": {
    "code": "VALIDATION_FAILED",
    "message": "Some fields need attention.",
    "fields": { "phone": "Enter a 10-digit mobile number." }
  }
}
```

| HTTP | `code`                | When |
| ---- | --------------------- | ---- |
| 400  | `BAD_REQUEST`         | Malformed JSON, bad query param |
| 401  | `UNAUTHENTICATED`     | Missing or expired access token |
| 403  | `FORBIDDEN`           | Valid token, inactive account |
| 404  | `NOT_FOUND`           | Unknown slug / id / order number |
| 409  | `CONFLICT`            | Slug taken, illegal status transition |
| 422  | `VALIDATION_FAILED`   | Body failed validation. `fields` populated |
| 429  | `RATE_LIMITED`        | Too many requests. `Retry-After` header set |
| 500  | `INTERNAL`            | Logged with request id; message is generic |

Every response carries `X-Request-Id`. It is in the log line too — that is how a
customer complaint becomes a log search.

---

## Middleware order

```mermaid
flowchart LR
    A[Request] --> B[RequestID]
    B --> C[Recover]
    C --> D[Logger]
    D --> E[CORS]
    E --> F[RateLimit]
    F --> G{Route group}
    G -->|public| I[Handler]
    G -->|admin| H[RequireAdmin]
    H --> I
    I --> J[Response]
```

---

# Public endpoints

No authentication. Rate limited by IP.

### `GET /health`

Liveness for the host. Returns `{"data":{"status":"ok","db":"ok"}}`. Pings the
pool with a 2s timeout.

---

### `GET /categories`

Used by: home page category grid, shop filter rail, admin product form.

Returns active categories ordered by `position`, each with a live product count.

```json
{ "data": [
  { "id":"...", "slug":"desk", "name":"Desk",
    "description":"Things that sit between a keyboard and a wall.",
    "productCount": 14 }
] }
```

---

### `GET /products`

Used by: `/shop`, `/c/[category]`, home "new this week".

| Param | Type | Default | Notes |
| ----- | ---- | ------- | ----- |
| `category` | slug | — | repeatable |
| `material` | `PLA+`\|`PETG`\|`TPU` | — | repeatable |
| `colour` | string | — | matches `product_variants.colour_name` |
| `minPaise` / `maxPaise` | int | — | |
| `sort` | `newest`\|`price_asc`\|`price_desc`\|`fastest` | `newest` | |
| `page` | int ≥ 1 | 1 | |
| `limit` | int 1–48 | 12 | |

Only `status = 'active'` and `deleted_at IS NULL`. Each item carries the spec
line fields and its variant swatches, because the card renders them.

```json
{
  "data": [{
    "id":"...", "slug":"desk-pen-cup", "name":"Desk pen cup",
    "pricePaise":49900, "material":"PLA+", "layerHeightMm":0.24,
    "weightG":66, "printTimeMinutes":242, "leadTimeDays":4,
    "isMadeToOrder":true,
    "thumbnail":{"url":"https://...","alt":"Desk pen cup, bone"},
    "variants":[{"colourName":"Bone","colourHex":"#E8E8E3","isAvailable":true}]
  }],
  "meta": { "page":1, "limit":12, "total":14, "totalPages":2 }
}
```

**Validation:** unknown `sort` → 422. `limit > 48` → 422 rather than silently
clamping, so a broken caller is visible.

---

### `GET /products/:slug`

Used by: `/p/[slug]`.

Full product: description, every variant, every media row ordered by position,
and up to four related products from the same category.

404 when draft, archived or soft-deleted — a withdrawn product must not 200.

---

### `GET /shop-config`

Used by: checkout, cart and the footer — anything that needs a shop-wide
number rather than a product.

Returns only what the storefront renders. It is an explicit struct, never a
filtered map, so a new internal setting is private by default:

```json
{ "data": {
  "whatsappNumber":"9876543210", "upiVpa":"utsushi@okhdfcbank",
  "upiPayeeName":"Utsushi", "acceptingOrders":true,
  "flatShippingPaise":6000, "freeShippingThresholdPaise":150000,
  "dispatchDaysMin":3, "dispatchDaysMax":5
} }
```

No other setting is ever exposed publicly — `shop_announcement` and anything
added later stay behind `/admin/settings`.

---

### `POST /orders`

Used by: `/checkout`, both phases.

The single most important endpoint. **Prices are never taken from the client.**
The body sends what the customer chose; the server re-reads every product and
recomputes the total.

Request:

```json
{
  "customer": {
    "name":"Priya S", "phone":"9876543210", "email":null,
    "addressLine1":"Flat 402, ...", "addressLine2":null,
    "city":"Noida", "state":"Uttar Pradesh", "pincode":"201301"
  },
  "items": [
    { "productId":"...", "variantId":"...", "quantity":1 }
  ],
  "note": "Please pack the two together",
  "channel": "whatsapp"
}
```

Response `201`:

```json
{ "data": {
  "orderNumber":"UTS-00041",
  "subtotalPaise":49900, "shippingPaise":6000, "totalPaise":55900,
  "status":"received", "paymentStatus":"pending",
  "dispatchBy":"2026-12-16",
  "whatsappUrl":"https://wa.me/91XXXXXXXXXX?text=...",
  "upiUri":"upi://pay?pa=<vpa>&pn=Utsushi&am=559.00&cu=INR&tn=UTS-00041&tr=UTS-00041"
} }
```

`upiUri` is the phase 1 payment hand-off (`PAYMENTS.md`), built from the
`upi_vpa` and `upi_payee_name` settings. Note the unit: `am` is **rupees with
two decimals**, not paise — 55900 paise is `559.00`. It is an empty string
when `upi_vpa` is unset, exactly as `whatsappUrl` is empty without a shop
number.

**Server-side steps, in one transaction:**

```mermaid
sequenceDiagram
    participant C as Client
    participant H as OrderHandler
    participant S as OrderService
    participant R as Repos
    participant D as Postgres

    C->>H: POST /orders
    H->>H: bind + validate shape
    H->>S: Create(ctx, input)
    S->>R: ProductRepo.FindManyForOrder(ids)
    R->>D: SELECT ... WHERE id = ANY($1) AND status='active' AND deleted_at IS NULL
    S->>S: reject unknown/inactive product -> 422
    S->>S: reject unavailable variant -> 422
    S->>S: recompute unit prices, subtotal
    S->>R: SettingsRepo.Get(shipping keys)
    S->>S: shipping = subtotal >= threshold ? 0 : flat
    S->>D: BEGIN
    S->>D: INSERT orders (order_number via sequence)
    S->>D: INSERT order_items (snapshots)
    S->>D: INSERT order_events (null -> received)
    S->>D: COMMIT
    S-->>H: order + WhatsApp deep link
    H-->>C: 201
```

**Validation rules**

| Field | Rule |
| ----- | ---- |
| `customer.name` | 2–80 chars |
| `customer.phone` | digits only after stripping `+91`, spaces, dashes; 10–15 |
| `customer.pincode` | `^[1-9][0-9]{5}$` |
| `items` | 1–20 entries |
| `items[].quantity` | 1–50 |
| `items[].productId` | must exist, `status='active'` |
| `items[].variantId` | must belong to that product and be `is_available` |

**Errors:** `422` with per-field messages; `409 ORDERS_CLOSED` when the
`accepting_orders` setting is `false`.

**Rate limit:** 5 per IP per 10 minutes.

---

### `GET /orders/:orderNumber`

Used by: `/track`.

Requires `?phone=` matching the order. Without it, `404` — not `401`, so the
endpoint does not confirm whether an order number exists.

Returns status, the event timeline and item names. **Never** returns the full
address or email.

---

### `POST /quotes`

Used by: `/custom`.

`multipart/form-data` because of the model file. Fields mirror
`quote_requests`. The file itself is **not** posted here — see
`STORAGE_AND_MEDIA.md`: the client first calls `POST /uploads/sign`, PUTs
straight to R2, then sends the resulting key.

| Field | Rule |
| ----- | ---- |
| `name` | 2–80 |
| `phone` | as above |
| `description` | required unless `fileKey` present |
| `material` | `PLA+`\|`PETG`\|`TPU`\|`unsure` |
| `finish` | `draft`\|`standard`\|`fine` |
| `quantity` | 1–1000 |
| `fileKey` | optional, must be a key this server signed |

Response `201` with `{ "reference": "Q-0007" }`.

**Rate limit:** 3 per IP per hour.

---

### `POST /uploads/sign`

Used by: `/custom` (model files) and the admin media picker (images).

Returns a presigned PUT URL. Body: `{ "filename":"knob.stl", "contentType":"model/stl", "sizeBytes":184320, "purpose":"quote" }`.

Rejects: unknown extension, `sizeBytes` over the per-purpose cap, `purpose`
other than `quote` or `product_image` (the latter requires an admin token).

---

### `POST /payments/payu/start` · `POST /payments/payu/return` · `POST /payments/payu/webhook`

Online payment through PayU, documented in `PAYMENTS.md`. All three answer
`501` (start), a redirect to `/track` (return) or a plain `200` (webhook) while
`PAYU_KEY` is empty.

- **start** takes `{orderNumber, phone}` and answers `{action, fields}`: a signed
  form the browser POSTs to PayU. A wrong phone or unknown order is `404`, as
  for tracking. A manual order, a cancelled order or a paid order is `409`.
- **return** is where PayU sends the customer's browser (a form POST). It
  settles the result and answers `303` to `/order/<number>?pay=success|failed|pending|unverified`,
  or to `/track` for a transaction we did not issue. A `GET` here just redirects to `/track`.
- **webhook** is PayU's own notification. Only the transaction id is read from it,
  and the server then asks PayU what happened; the notification itself proves
  nothing. Always `200`.

`POST /orders` also takes `paymentMethod`: omitted or `upi_manual` for the manual
flow, `payu` for online payment (needs PayU on, and an email of 50 characters or fewer).

### `POST /payments/razorpay/order` · `POST /payments/razorpay/webhook`

Phase 2 only, documented in `PAYMENTS.md`. Both return `501 NOT_IMPLEMENTED`
while `RAZORPAY_KEY_ID` is empty, so the route exists and the frontend can be
built against it before the account is live.

---

# Admin endpoints

All under `/api/v1/admin`. All require a valid access token. All rate limited
per account, not per IP.

### Authentication

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as API
    participant D as DB

    B->>A: POST /admin/auth/login {email, password}
    A->>D: SELECT admin_users WHERE email
    A->>A: bcrypt.Compare (constant time); dummy-hash on miss
    A->>D: INSERT refresh_tokens (sha256 hash)
    A->>D: UPDATE last_login_at
    A-->>B: Set-Cookie uts_at (15m) + uts_rt (30d), both httpOnly
    Note over B,A: access token expires
    B->>A: POST /admin/auth/refresh (cookie)
    A->>D: find by hash, check not revoked/expired
    A->>D: revoke old, insert new (rotation)
    A-->>B: new cookies
    B->>A: POST /admin/auth/logout
    A->>D: revoke all tokens for this user
    A-->>B: clear cookies
```

| Method | Path | Notes |
| ------ | ---- | ----- |
| `POST` | `/admin/auth/login` | 422 on bad shape, `401 INVALID_CREDENTIALS` on wrong pair. Identical timing and message for unknown email and wrong password. Rate limit 5 / 15 min / IP |
| `POST` | `/admin/auth/refresh` | Rotation + reuse detection. A revoked token revokes the whole family and returns 401 |
| `POST` | `/admin/auth/logout` | Revokes all live tokens for the account |
| `GET`  | `/admin/auth/me` | `{id, name, email, role}`. Used to gate the admin shell on load |
| `POST` | `/admin/auth/password` | Requires current password. Revokes every other session |

### Dashboard

| Method | Path | Returns |
| ------ | ---- | ------- |
| `GET` | `/admin/dashboard` | Counts by order status, today's and this week's revenue in paise, new quotes count, the five oldest unfulfilled orders, low-availability variants |

One handler, one query per widget, no N+1.

### Products

| Method | Path | Notes |
| ------ | ---- | ----- |
| `GET` | `/admin/products` | Includes `draft` and `archived`; `?status=`, `?q=` search on name/slug |
| `POST` | `/admin/products` | Creates product + variants + media in one transaction. `409` if slug taken by a live product |
| `GET` | `/admin/products/:id` | Full record including soft-deleted |
| `PATCH` | `/admin/products/:id` | Partial. Variants and media replaced wholesale when supplied |
| `DELETE` | `/admin/products/:id` | Soft delete: sets `deleted_at`, never removes rows referenced by orders |
| `POST` | `/admin/products/:id/restore` | Clears `deleted_at`. `409` if the slug was taken meanwhile |

Every mutating call triggers an ISR revalidation ping to the frontend for the
affected paths.

Admin product responses add `extraCostPaise`, `filamentPricePerKgPaise` and a
per-variant `filamentPricePerKgPaise` (costing, admin only; send `null` to clear
the product's). Variants take an optional `imageUrl`, which the public product
also returns. `compareAtPaise`, when set, must be above `pricePaise` (`422`).
Media `kind` is optional and defaults to `plain`.

### Categories

`GET` / `POST` / `PATCH` / `DELETE` at `/admin/categories[/:id]`. Delete is
refused with `409` while live products reference the category — reassign first.

### Orders

| Method | Path | Notes |
| ------ | ---- | ----- |
| `GET` | `/admin/orders` | `?status=`, `?paymentStatus=`, `?source=`, `?q=` (order number or phone), paginated. Rows carry `source`, `itemsDone`, `itemsTotal`. Default sort: oldest unfulfilled first — this is the work queue |
| `GET` | `/admin/orders/:id` | Items, events, full address |
| `PATCH` | `/admin/orders/:id/status` | `{to, note}`. Validates the transition against the state machine in `ARCHITECTURE.md` §6; illegal transition → `409 INVALID_TRANSITION`. Writes `order_events` in the same transaction |
| `POST` | `/admin/orders/:id/payment/recheck` | Asks PayU about the order's unsettled online payments and applies the answer. `409` when there is nothing to check. Same envelope as the others |
| `PATCH` | `/admin/orders/:id/payment` | `{paymentStatus, paymentRef}`. This is how a manual UPI transfer is marked paid |
| `PATCH` | `/admin/orders/:id/note` | Admin-only note |
| `POST` | `/admin/orders` | An order entered by hand. `{customer, items, source, shippingPaise, paymentStatus (pending\|paid), paymentRef, adminNote, customerNote, relatedOrderId, relationKind}`. An item is a catalogue line `{productId, variantId?, quantity, noCharge?}` (priced by the server) or a custom line `{name, unitPricePaise, quantity}`. `paid` needs `paymentRef`, as for the payment endpoint. Status `received`, `payment_method` `upi_manual`. Sends no owner alert. `201` with the usual order envelope |
| `GET` | `/admin/orders/sources` | `[{source, count}]`, busiest first. Feeds the source suggestions |
| `PATCH` | `/admin/orders/:id/items/:itemId` | `{isDone}`. Ticks a line on the production checklist. `404` if the item is not in that order, `409` if the order is cancelled. Never changes the status |

The order detail also returns `relatedOrder` (`{id, orderNumber, kind}`) for a return or replacement, `linkedOrders` (`{id, orderNumber, kind, status}`) for orders pointing at this one, and `isDone` on each item. The dashboard adds `ordersBySource` (last 30 days, cancelled left out).

### Quotes

| Method | Path | Notes |
| ------ | ---- | ----- |
| `GET` | `/admin/quotes` | `?status=`, paginated, newest first |
| `GET` | `/admin/quotes/:id` | Includes a presigned **GET** URL for the model file, valid 15 minutes |
| `PATCH` | `/admin/quotes/:id` | `{status, quotedPricePaise, adminNote}` |

### Settings

`GET /admin/settings` returns every key. `PUT /admin/settings` takes a partial
map and upserts. Unknown keys → `422`, so a typo cannot create a dead setting.
`electricity_rate_per_kwh_paise` (may be blank) and `printer_power_watts` are
costing settings, admin only; `/shop-config` never returns them.

---

## Pagination

Offset pagination (`page`, `limit`). Cursor pagination is not needed at a scale
where the largest table will hold a few thousand rows, and offset keeps the
admin "page 3" link honest.

---

## Idempotency

`POST /orders` accepts an optional `Idempotency-Key` header. The key and the
resulting order number are cached for 24 hours, so a double-tapped checkout
button on a flaky 4G connection produces one order, not two.

---

## Implementation notes

Where the running code differs from the sections above, it differs here and
nowhere else.

**Auth routes and the token requirement.** `/admin/auth/login`,
`/admin/auth/refresh` and `/admin/auth/logout` sit *outside* the
`RequireAdmin` middleware, despite the blanket statement that every
`/admin/*` route needs an access token. They have to: login has no token
yet, and refresh and logout are reached precisely when the access token has
expired. Each is guarded by what it carries instead — a password, or a
refresh cookie that must hash to a live row. Every other admin route is
behind `RequireAdmin`.

**Admin rate limit position.** The 600/min admin bucket is keyed on the
account, so it runs *after* `RequireAdmin` rather than before the route
group as the middleware diagram draws it: the key does not exist until the
token has been verified. Public buckets are keyed on IP and sit where the
diagram shows.

**Account lockout response.** Ten failed logins for one account inside an
hour lock it for an hour (`SECURITY.md`). That answers `429 RATE_LIMITED`
with `Retry-After`, matching the per-IP limit, because a distinct status
would confirm the address exists. The counter is in process memory, so a
restart forgets it and a second instance would count separately — the same
trade-off and the same trigger as the IP rate limiter.

**Dashboard revenue.** "Today" and "this week" are boundaries in
`Asia/Kolkata`, not in the database's UTC, and revenue counts only orders at
`payment_status = 'paid'`. An order at `pending` is not revenue.

**`POST /quotes` content type.** Accepts `application/json` as well as
`multipart/form-data`. The section above specifies multipart while also
noting the file never passes through this endpoint, so both bind.

**Not yet built.** Two things this document describes are not implemented,
because the R2 upload service they depend on does not exist yet:

- `GET /admin/quotes/:id` returns the stored file key, not a presigned GET
  URL valid 15 minutes.
- Mutating admin calls do **not** ping the frontend ISR revalidation hook.
  `FRONTEND_REVALIDATE_URL` is loaded by the config but unused.
