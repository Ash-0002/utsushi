# Database

PostgreSQL 16 on Neon. Schema lives in `backend/migrations` as numbered plain
SQL. This document is the explanation; the migrations are the truth.

---

## Conventions

| Rule | Reason |
| ---- | ------ |
| `id UUID PRIMARY KEY DEFAULT gen_random_uuid()` | No sequence to leak order volume, safe to generate client-side later |
| Money as `INTEGER` paise, never `FLOAT` or `MONEY` | ₹499.00 is `49900`. Floats lose rupees |
| `created_at`, `updated_at` as `TIMESTAMPTZ NOT NULL DEFAULT now()` | Always UTC. `updated_at` maintained by trigger |
| Soft delete only on `products` (`deleted_at`) | An order must still render a product that was withdrawn |
| Enums as `TEXT` + `CHECK` constraint | Adding a value is a one-line migration, not an `ALTER TYPE` dance |
| Slugs `CITEXT UNIQUE` | `/p/Desk-Pen-Cup` and `/p/desk-pen-cup` are the same page |

---

## Entity relationships

```mermaid
erDiagram
    admin_users ||--o{ refresh_tokens : "has"
    admin_users ||--o{ order_events : "records"
    categories  ||--o{ products : "contains"
    products    ||--o{ product_variants : "has"
    products    ||--o{ product_media : "has"
    products    ||--o{ order_items : "referenced by"
    product_variants ||--o{ order_items : "referenced by"
    orders      ||--o{ order_items : "contains"
    orders      ||--o{ order_events : "has"

    admin_users {
        uuid id PK
        citext email UK
        text password_hash
        text name
        text role
        bool is_active
        timestamptz last_login_at
    }
    refresh_tokens {
        uuid id PK
        uuid admin_user_id FK
        text token_hash UK
        timestamptz expires_at
        timestamptz revoked_at
    }
    categories {
        uuid id PK
        citext slug UK
        text name
        text description
        int position
        bool is_active
    }
    products {
        uuid id PK
        citext slug UK
        uuid category_id FK
        text name
        text description
        text material
        numeric layer_height_mm
        int weight_g
        int print_time_minutes
        text dimensions_mm
        int heat_limit_c
        int price_paise
        int lead_time_days
        text status
        timestamptz deleted_at
    }
    product_variants {
        uuid id PK
        uuid product_id FK
        text colour_name
        text colour_hex
        text sku UK
        int price_delta_paise
        bool is_available
    }
    product_media {
        uuid id PK
        uuid product_id FK
        text url
        text alt
        text kind
        int position
    }
    orders {
        uuid id PK
        text order_number UK
        text customer_name
        text phone
        text address_line1
        text pincode
        int subtotal_paise
        int total_paise
        text status
        text payment_status
        text channel
    }
    order_items {
        uuid id PK
        uuid order_id FK
        uuid product_id FK
        uuid variant_id FK
        text product_name_snapshot
        int unit_price_paise
        int quantity
    }
    order_events {
        uuid id PK
        uuid order_id FK
        text from_status
        text to_status
        text note
        uuid created_by FK
    }
    quote_requests {
        uuid id PK
        text reference UK
        text name
        text phone
        text description
        text material
        int quantity
        text file_url
        text status
        int quoted_price_paise
    }
```

---

## Tables

### `admin_users`

The only accounts in the system. Created by CLI (`cmd/admin create`), never by
an HTTP endpoint — there is no registration route and there never will be.

| Column | Type | Notes |
| ------ | ---- | ----- |
| `id` | `UUID` PK | |
| `email` | `CITEXT` | unique, case-insensitive |
| `password_hash` | `TEXT` | bcrypt, cost 12 |
| `name` | `TEXT` | shown in the admin header |
| `role` | `TEXT` | `CHECK (role IN ('owner'))`. One value today. Widening it later is a one-line migration |
| `is_active` | `BOOLEAN` | `false` blocks login without deleting history |
| `last_login_at` | `TIMESTAMPTZ` | null until first login |

### `refresh_tokens`

Rotating refresh tokens. The raw token is returned to the browser once, in an
httpOnly cookie; only its SHA-256 hash is stored, so a database leak does not
hand over live sessions.

| Column | Type | Notes |
| ------ | ---- | ----- |
| `token_hash` | `TEXT` | unique. SHA-256 of the raw token |
| `expires_at` | `TIMESTAMPTZ` | 30 days |
| `revoked_at` | `TIMESTAMPTZ` | set on logout and on rotation |
| `user_agent`, `ip` | `TEXT` | for "you were signed out" diagnosis |

Rotation rule: every refresh issues a new token and revokes the old one. Re-use
of an already-revoked token revokes the entire family — the standard reuse
detection.

### `categories`

Six of them at most, ordered by hand. `is_active=false` hides a category whose
products are not ready, without deleting it.

### `products`

The spec columns are not decoration — they are the differentiator and they are
rendered on every card.

| Column | Type | Notes |
| ------ | ---- | ----- |
| `material` | `TEXT` | `CHECK (material IN ('PLA+','PETG','TPU'))` |
| `layer_height_mm` | `NUMERIC(3,2)` | e.g. `0.24` |
| `weight_g` | `INTEGER` | grams of filament |
| `print_time_minutes` | `INTEGER` | rendered as `4 H 02 M` |
| `dimensions_mm` | `TEXT` | `80 × 80 × 95`, free text — not arithmetic |
| `heat_limit_c` | `INTEGER` | derived from material but stored, since it can be overridden |
| `price_paise` | `INTEGER` | base price |
| `lead_time_days` | `INTEGER` | shown on the card, the product page and the cart |
| `status` | `TEXT` | `draft` \| `active` \| `archived` |
| `deleted_at` | `TIMESTAMPTZ` | soft delete. Every public query filters `deleted_at IS NULL` |

### `product_variants`

One row per filament colour. `price_delta_paise` is normally `0`; it exists so a
colour that costs more does not need a second product.

`is_available=false` renders the swatch greyed out rather than hiding it — the
design calls for "slate is out of filament, back next week".

Migration 0012 adds `image_url` (nullable, the one picture shown when the colour
is picked) and `filament_price_per_kg_paise` (nullable, overrides the product's
filament price for this colour). `products` gains `extra_cost_paise` (default 0)
and `filament_price_per_kg_paise`. The filament and extra-cost columns are
admin-only costing inputs and are never in a public response.

### `product_media`

| Column | Notes |
| ------ | ----- |
| `kind` | `CHECK (kind IN ('plain','in_use','in_hand','scale','macro'))` — the four-shot rule from the design, enforced in data |
| `position` | integer sort, 0 is the card thumbnail |

### `orders`

No `user_id`. Guest checkout only.

| Column | Notes |
| ------ | ----- |
| `order_number` | `UTS-00041`, human-readable, from a sequence. Shared with the customer |
| `phone` | E.164-ish, normalised to digits. Used with `order_number` to authorise tracking |
| `status` | `received` \| `queued` \| `printing` \| `packed` \| `shipped` \| `delivered` \| `cancelled` |
| `payment_status` | `pending` \| `paid` \| `refunded` \| `failed` |
| `payment_method` | `upi_manual` \| `payu` \| `razorpay` \| `cod`. `payu` since migration 0013 |
| `channel` | `whatsapp` \| `web` — which checkout produced it. Tells us when to switch phases |
| `subtotal_paise`, `shipping_paise`, `total_paise` | all integers; `total = subtotal + shipping` is asserted in the service |
| `source` | Where the order came from (migration 0011): `website`, `instagram`, or any tag the owner types. 1-30 chars, lowercase letters, digits, spaces, hyphens. Separate from `channel`. Backfilled from `channel` |
| `related_order_id`, `relation_kind` | A return, replacement or issue linked to the order it is about (`return` \| `replacement` \| `issue`). Both set or both null; never itself. An order that has linked orders cannot be deleted until they are unlinked |

### `order_items`

Snapshot columns (`product_name_snapshot`, `colour_snapshot`,
`unit_price_paise`) are copied at order time. A price change next month must not
rewrite last month's invoice. `product_id` is kept as a nullable FK for
reporting; the order renders from the snapshot.

`is_done` (migration 0011) is the production checklist tick for one line. It
never changes the order's status.

### `order_events`

Append-only. One row per status transition, with `created_by` pointing at the
admin who made it. This is the audit trail referenced in `ARCHITECTURE.md` §7.

### `payment_attempts`

One row per trip to PayU for one order (migration 0013). A failed attempt followed
by a successful retry is two rows. Admin only: the public tracking read never
loads it.

| Column | Notes |
| ------ | ----- |
| `order_id` | FK to `orders`, cascades |
| `txnid` | Unique. What PayU calls the transaction; we generate it (`ut` + 20 hex) |
| `amount_paise` | The order's total at the moment the customer was sent to PayU. PayU's answer is compared with this, never with anything the browser says |
| `status` | `pending` \| `success` \| `failure` |
| `provider_ref`, `bank_ref`, `mode` | PayU's id, the bank's reference (UPI: the RRN), and the method used |
| `error_message` | The bank's reason for a failure, or a warning for the owner (wrong amount, paid twice). Kept here, not in `order_events`, because the customer can read the timeline |

### `quote_requests`

The custom-print funnel. `file_url` points at an R2 object; the file itself is
never stored in Postgres.

| Column | Notes |
| ------ | ----- |
| `reference` | `Q-0007`, quoted back to the customer |
| `status` | `new` \| `quoted` \| `accepted` \| `declined` \| `expired` |
| `quoted_price_paise` | null until the owner replies |
| `needed_by` | `DATE`, nullable |

### `settings`

A single-row-per-key store for things that must change without a deploy:
`whatsapp_number`, `free_shipping_threshold_paise`, `flat_shipping_paise`,
`dispatch_days_min`, `dispatch_days_max`, `shop_announcement`.

---

## Indexes

Every index below exists because a specific query needs it.

| Index | Serves |
| ----- | ------ |
| `products (slug) UNIQUE WHERE deleted_at IS NULL` | `GET /products/:slug` |
| `products (category_id, status, position)` | category listing, sorted |
| `products (status, created_at DESC) WHERE deleted_at IS NULL` | "new this week" |
| `product_variants (product_id, position)` | variant fetch per product |
| `product_media (product_id, position)` | gallery fetch |
| `orders (order_number) UNIQUE` | tracking lookup |
| `orders (phone, created_at DESC)` | "all orders from this customer" in admin |
| `orders (status, created_at DESC)` | admin queue, the default screen |
| `order_items (order_id)` | order detail |
| `order_events (order_id, created_at)` | timeline |
| `quote_requests (status, created_at DESC)` | admin quote list |
| `refresh_tokens (token_hash) UNIQUE` | refresh lookup |
| `refresh_tokens (admin_user_id) WHERE revoked_at IS NULL` | revoke-all on logout |

No index is added "just in case". At this data volume a sequential scan on a
200-row table is faster than an index anyway; the ones above exist for
correctness (uniqueness) or because they serve the admin queue, which is the
only screen loaded dozens of times a day.

---

## Migrations

Plain SQL, numbered, forward-only in production.

```
backend/migrations/
  0001_extensions.up.sql        / .down.sql
  0002_admin_users.up.sql       / .down.sql
  0003_catalogue.up.sql         / .down.sql
  0004_orders.up.sql            / .down.sql
  0005_quotes_and_settings.up.sql / .down.sql
  0006_seed_settings.up.sql     / .down.sql
  0011_order_workflow.up.sql    / .down.sql
```

Applied by `go run ./cmd/migrate up`. The runner keeps a `schema_migrations`
table of applied version numbers and wraps each file in a transaction, so a
failing migration leaves nothing half-applied.

`down` files exist for local development. **We do not run `down` in
production** — a forward fix migration is always written instead.

### Rules

1. One concern per migration file.
2. Never edit a migration that has run anywhere but your own laptop. Write a new one.
3. Adding a column: always `NULL` or with a `DEFAULT`, never `NOT NULL` without a default on a populated table.
4. Dropping a column happens in two deploys — stop writing it, then drop it.

---

## Example rows

```sql
-- a product with its variants and the first two images
INSERT INTO products (slug, category_id, name, description, material,
                      layer_height_mm, weight_g, print_time_minutes,
                      dimensions_mm, heat_limit_c, price_paise,
                      lead_time_days, status)
VALUES ('desk-pen-cup', :desk_id, 'Desk pen cup',
        'Weighted base, 2.4 mm walls...', 'PLA+',
        0.24, 66, 242, '80 × 80 × 95', 55, 49900, 4, 'active');

INSERT INTO product_variants (product_id, colour_name, colour_hex, sku, position)
VALUES (:p, 'Bone',  '#E8E8E3', 'UTS-PENCUP-BONE',  0),
       (:p, 'Black', '#1A1A1A', 'UTS-PENCUP-BLACK', 1),
       (:p, 'Cyan',  '#5AC8E8', 'UTS-PENCUP-CYAN',  2);
```
